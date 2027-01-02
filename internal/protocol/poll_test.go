package protocol

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrokerClient_GetMessage_SendsStatus(t *testing.T) {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Query().Get("status"))
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	b := NewBrokerClient(server.Client(), server.URL, "", "", nil)
	b.sessionID = "s"

	for _, status := range []RunnerStatus{StatusBusy, StatusOnline} {
		_, err := b.GetMessage(context.Background(), status, "3.0.0", "Linux", "X64")
		require.NoError(t, err)
	}
	assert.Equal(t, []string{"Busy", "Online"}, seen)
}

type sourceFunc func(ctx context.Context) (*BrokerMessage, error)

func (f sourceFunc) GetMessage(ctx context.Context, _ RunnerStatus, _, _, _ string) (*BrokerMessage, error) {
	return f(ctx)
}

// fakeStatus is a StatusFunc whose value and wake-ups the test drives.
type fakeStatus struct {
	mu      sync.Mutex
	status  RunnerStatus
	changed chan struct{}
}

func newFakeStatus(s RunnerStatus) *fakeStatus {
	return &fakeStatus{status: s, changed: make(chan struct{})}
}

func (f *fakeStatus) get() (RunnerStatus, <-chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status, f.changed
}

func (f *fakeStatus) set(s RunnerStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = s
	close(f.changed)
	f.changed = make(chan struct{})
}

type pollResult struct {
	msg *BrokerMessage
	err error
}

// startPoll runs PollMessage on a source that stays open until its context ends or answer is closed.
func startPoll(ctx context.Context, t *testing.T, f *fakeStatus, answer chan struct{}) <-chan pollResult {
	t.Helper()
	entered := make(chan struct{})
	src := sourceFunc(func(ctx context.Context) (*BrokerMessage, error) {
		close(entered)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-answer:
			return &BrokerMessage{MessageID: 7}, nil
		}
	})
	out := make(chan pollResult, 1)
	go func() {
		msg, err := PollMessage(ctx, src, f.get, "3.0.0", "Linux", "X64")
		out <- pollResult{msg, err}
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("poll did not start")
	}
	return out
}

func waitPoll(t *testing.T, out <-chan pollResult) pollResult {
	t.Helper()
	select {
	case r := <-out:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("poll did not return")
		return pollResult{}
	}
}

func TestPollMessage_RestartsWhenStatusChanges(t *testing.T) {
	f := newFakeStatus(StatusBusy)
	out := startPoll(context.Background(), t, f, nil)
	f.set(StatusOnline)
	r := waitPoll(t, out)
	assert.NoError(t, r.err)
	assert.Nil(t, r.msg)
}

func TestPollMessage_IgnoresWakeUpWithoutChange(t *testing.T) {
	f := newFakeStatus(StatusBusy)
	answer := make(chan struct{})
	out := startPoll(context.Background(), t, f, answer)
	f.set(StatusBusy)
	select {
	case <-out:
		t.Fatal("poll ended although the status is the same")
	case <-time.After(50 * time.Millisecond):
	}
	close(answer)
	require.NotNil(t, waitPoll(t, out).msg)
}

func TestPollMessage_KeepsMessageThatArrivesWithTheChange(t *testing.T) {
	f := newFakeStatus(StatusBusy)
	src := sourceFunc(func(ctx context.Context) (*BrokerMessage, error) {
		f.set(StatusOnline)
		<-ctx.Done()
		return &BrokerMessage{MessageID: 7}, nil
	})
	msg, err := PollMessage(context.Background(), src, f.get, "3.0.0", "Linux", "X64")
	require.NoError(t, err)
	require.NotNil(t, msg)
}

func TestPollMessage_ParentCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	out := startPoll(ctx, t, newFakeStatus(StatusOnline), nil)
	cancel()
	assert.ErrorIs(t, waitPoll(t, out).err, context.Canceled)
}

func TestPollMessage_NoStatusSendsNothing(t *testing.T) {
	src := sourceFunc(func(context.Context) (*BrokerMessage, error) {
		t.Error("polled")
		return nil, nil
	})
	msg, err := PollMessage(context.Background(), src, newFakeStatus("").get, "3.0.0", "Linux", "X64")
	assert.NoError(t, err)
	assert.Nil(t, msg)
}

func TestBrokerMessage_CancelledJobID(t *testing.T) {
	tests := []struct {
		name, kind, body, want string
	}{
		{"valid", "jobcancellation", `{"jobId":"j-1","timeout":"00:05:00"}`, "j-1"},
		{"wrong type", "RunnerJobRequest", `{"jobId":"j-1"}`, ""},
		{"broken JSON", "JobCancellation", `{`, ""},
		{"empty id", "JobCancellation", `{"jobId":""}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok := (&BrokerMessage{MessageType: tt.kind, Body: tt.body}).CancelledJobID()
			assert.Equal(t, tt.want, id)
			assert.Equal(t, tt.want != "", ok)
		})
	}
	assert.True(t, (&BrokerMessage{MessageType: "pipelineAgentJobRequest"}).IsJobRequest())
	assert.False(t, (&BrokerMessage{MessageType: "JobCancellation"}).IsJobRequest())
}
