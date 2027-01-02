package supervisor

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepoWorker_HoldStopsPollingButRunsArrivedJob(t *testing.T) {
	resMgr, err := NewResourceManager(1)
	require.NoError(t, err)
	w, err := NewRepoWorker("a", config.RepoConfig{}, resMgr, nil)
	require.NoError(t, err)

	var polls, ran atomic.Int32
	finish := make(chan struct{})
	queue := make(chan *protocol.BrokerMessage)
	w.SetBrokerClient(&countingBroker{mockBrokerClient{msgQueue: queue}, &polls})
	w.SetRunServiceClient(&mockRunServiceClient{acquireFn: func(context.Context, string, string, string, string) (*protocol.JobSpecification, error) {
		ran.Add(1)
		<-finish
		return nil, context.Canceled
	}})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, w.Start(ctx, ctx))
	require.Eventually(t, func() bool { return polls.Load() == 1 }, 5*time.Second, time.Millisecond)

	active, polling := resMgr.gate.Hold(time.Minute)
	assert.Equal(t, []int{0, 1}, []int{active, polling})
	queue <- &protocol.BrokerMessage{MessageID: 1, MessageType: "RunnerJobRequest"}
	require.Eventually(t, func() bool { return ran.Load() == 1 }, time.Second, time.Millisecond, "a job that arrived is not delayed")
	active, _ = resMgr.gate.Hold(time.Minute)
	assert.Equal(t, 1, active)
	require.Eventually(t, func() bool { return polls.Load() == 2 }, 5*time.Second, time.Millisecond, "the running job keeps polling, for a cancel")

	close(finish)
	require.Eventually(t, func() bool { a, p := resMgr.gate.Hold(time.Minute); return a == 0 && p == 0 }, 5*time.Second, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	assert.EqualValues(t, 2, polls.Load(), "no poll after the last job")

	resMgr.gate.Release()
	require.Eventually(t, func() bool { return polls.Load() == 3 }, 5*time.Second, time.Millisecond)
	cancel()
	require.NoError(t, w.Stop(context.Background()))
}

type countingBroker struct {
	mockBrokerClient
	polls *atomic.Int32
}

func (b *countingBroker) GetMessage(ctx context.Context, status protocol.RunnerStatus, v, os, arch string) (*protocol.BrokerMessage, error) {
	b.polls.Add(1)
	return b.mockBrokerClient.GetMessage(ctx, status, v, os, arch)
}
