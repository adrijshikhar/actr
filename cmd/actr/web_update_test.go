package main

import (
	"context"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRestartArgsAndEnvKeepTheTokenOutOfTheArguments(t *testing.T) {
	args := restartArgs("/new/actr", []string{"/old/actr", "web", "--port", "1"})
	assert.Equal(t, []string{"/new/actr", "web", "--port", "1", "--no-open"}, args)
	assert.Equal(t, args, restartArgs("/new/actr", args), "--no-open once")
	env := restartEnv([]string{"A=1", "ACTR_WEB_TOKEN=old"}, "new")
	assert.Equal(t, []string{"A=1", "ACTR_WEB_TOKEN=new"}, env)
}

func TestNewProgramStartsOnlyAfterAnUpdate(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager, run := newUpdateManager(ctx, t.TempDir(), nil, func() {})
	require.NotNil(t, manager)
	assert.NoError(t, run("token"))
}

func TestDemoUpdate(t *testing.T) {
	now := time.Now()
	demo := newDemoUpdates(func() time.Time { return now })
	ctx := context.Background()
	state := func() string {
		st, err := demo.Status(ctx)
		require.NoError(t, err)
		return st.State
	}
	require.NoError(t, demo.Install(ctx, true))
	assert.Equal(t, "waiting", state())
	require.NoError(t, demo.Cancel(ctx))
	require.NoError(t, demo.Install(ctx, true))
	now = now.Add(demoWait)
	assert.Equal(t, "installing", state())
	require.ErrorIs(t, demo.Cancel(ctx), web.ErrUpdateNoCancel)
	now = now.Add(demoStep)
	assert.Equal(t, "restarting", state())
	now = now.Add(demoStep)
	assert.Equal(t, "idle", state())
	require.ErrorIs(t, demo.Install(ctx, false), web.ErrUpdateNone)
}
