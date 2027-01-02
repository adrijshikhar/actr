package engine

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJobCancels_CancelsOnlyTheNamedJob(t *testing.T) {
	j := NewJobCancels()
	one, doneOne := j.Track(context.Background(), "ABC-1")
	defer doneOne()
	two, doneTwo := j.Track(context.Background(), "abc-2")
	defer doneTwo()

	require.True(t, j.Cancel("abc-1"), "GUIDs compare without case")
	assert.ErrorIs(t, one.Err(), context.Canceled)
	assert.NoError(t, two.Err())
}

func TestJobCancels_UnknownJob(t *testing.T) {
	var j JobCancels
	assert.False(t, j.Cancel("nope"))
	ctx, done := j.Track(context.Background(), "a")
	done()
	assert.Error(t, ctx.Err(), "done frees the context")
	assert.False(t, j.Cancel("a"), "done removes the entry")
}
