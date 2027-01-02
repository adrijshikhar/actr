package daemonlog

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func line(level, msg string) string { return stamp + "level=" + level + " msg=" + msg + "\n" }

func writeLog(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "daemon.log")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func appendLog(t *testing.T, path, content string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = file.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, file.Close())
}

func read(t *testing.T, path string, q Query) Page {
	t.Helper()
	page, err := Read(t.Context(), path, q)
	require.NoError(t, err)
	return page
}

func messages(entries []Entry) []string {
	out := []string{}
	for _, entry := range entries {
		out = append(out, entry.Message)
	}
	return out
}

// numbered has daemon lines m0..m(n-1), each followed by job output that crosses blocks.
func numbered(n int) (string, []string) {
	var b strings.Builder
	var want []string
	for i := range n {
		b.WriteString(line("INFO", fmt.Sprintf("m%d", i)))
		b.WriteString(strings.Repeat("[job] "+strings.Repeat("x", 500)+"\n", i%7*40))
		want = append(want, fmt.Sprintf("m%d", i))
	}
	return b.String(), want
}

func TestReadPagesBothWaysWithoutGapsOrDoubles(t *testing.T) {
	content, want := numbered(53)
	path := writeLog(t, content)
	page := read(t, path, Query{Limit: 10})
	assert.Equal(t, int64(len(content))+1, page.Cursor)
	all := page.Events
	for page.HasMore {
		page = read(t, path, Query{Limit: 10, Before: all[0].ID})
		all = append(append([]Entry{}, page.Events...), all...)
	}
	assert.Equal(t, want, messages(all))
	assert.Equal(t, int64(1), all[0].ID)

	forward := all[:1]
	for {
		page = read(t, path, Query{Limit: 10, After: forward[len(forward)-1].ID})
		forward = append(forward, page.Events...)
		if !page.HasMore {
			break
		}
	}
	assert.Equal(t, want, messages(forward))
}

func TestReadFilterAndSearch(t *testing.T) {
	path := writeLog(t, line("INFO", "Alpha")+line("WARN", "beta")+line("ERROR", "ALPHA")+"panic: alpha\n"+
		line("INFO", `x token=SECRET`))
	tests := []struct {
		q    Query
		want []string
	}{
		{Query{Level: "info"}, []string{"Alpha", "x"}},
		{Query{Level: "warning"}, []string{"beta"}},
		{Query{Level: "error"}, []string{"ALPHA"}},
		{Query{Search: "alpha"}, []string{"Alpha", "ALPHA", "panic: alpha"}},
		{Query{Search: "token=***"}, []string{"x"}},
		{Query{Search: "secret"}, []string{}},
	}
	for _, test := range tests {
		test.q.Limit = 50
		assert.Equal(t, test.want, messages(read(t, path, test.q).Events), "%+v", test.q)
	}
}

func TestReadScanLimit(t *testing.T) {
	job := strings.Repeat("[job] "+strings.Repeat("x", 100)+"\n", 100)
	path := writeLog(t, line("INFO", "old")+job+line("INFO", "mid")+job+line("INFO", "new"))
	for _, forward := range []bool{false, true} {
		q := Query{Limit: 50, ScanLimit: 1000}
		if forward {
			q.After = 1
		}
		var got []string
		for range 100 {
			page := read(t, path, q)
			if forward {
				got = append(got, messages(page.Events)...)
				q.After = page.Next
			} else {
				got = append(messages(page.Events), got...)
				q.Before = page.Next
			}
			if !page.HasMore {
				break
			}
			require.NotZero(t, page.Next)
		}
		want := []string{"old", "mid", "new"}
		if forward {
			want = want[1:]
		}
		assert.Equal(t, want, got)
	}
}

func TestReadEdges(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none.log")
	page := read(t, missing, Query{Limit: 5})
	assert.Equal(t, Page{Events: []Entry{}, Cursor: 1}, page)
	assert.True(t, read(t, missing, Query{Limit: 5, Before: 99}).Reset)

	path := writeLog(t, line("INFO", "a")+stamp+"level=INFO msg=half")
	assert.Equal(t, []string{"a"}, messages(read(t, path, Query{Limit: 5}).Events))
	assert.Empty(t, read(t, writeLog(t, "no newline"), Query{Limit: 5}).Events)
	for _, q := range []Query{{Before: 10_000}, {After: 10_000}, {Before: 4}, {After: 4}} {
		q.Limit = 5
		page := read(t, path, q)
		assert.True(t, page.Reset, "%+v", q)
		assert.Equal(t, []string{"a"}, messages(page.Events))
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := Read(ctx, path, Query{Limit: 5})
	assert.ErrorIs(t, err, context.Canceled)
}

func TestReadCutsLongLines(t *testing.T) {
	long := stamp + "level=ERROR msg=\"" + strings.Repeat("é ", 30_000) + "ghp_" + strings.Repeat("S", 100_000) + "\"\n"
	path := writeLog(t, line("INFO", "a")+long+line("INFO", "b"))
	for _, q := range []Query{{}, {After: 1}} {
		q.Limit = 5
		page := read(t, path, q)
		cut := page.Events[len(page.Events)-2]
		assert.Equal(t, "error", cut.Level)
		assert.LessOrEqual(t, len(cut.Message), maxLine)
		assert.NotContains(t, cut.Message, "ghp_")
		assert.NotContains(t, cut.Message, "SSSS")
		assert.Equal(t, "b", page.Events[len(page.Events)-1].Message)
	}
}

func TestFollow(t *testing.T) {
	path := writeLog(t, line("INFO", "before"))
	follower, reset, err := Follow(t.Context(), path, -1, Query{})
	require.NoError(t, err)
	assert.False(t, reset)
	poll := func() ([]string, bool) {
		changes, reset, _, err := follower.Poll(t.Context())
		require.NoError(t, err)
		got := []string{}
		for _, change := range changes {
			got = append(got, change.Message)
		}
		return got, reset
	}

	appendLog(t, path, "[job] x\n"+line("INFO", "one")+stamp+"level=INFO msg=tw")
	got, _ := poll()
	assert.Equal(t, []string{"one"}, got)
	appendLog(t, path, "o\n")
	got, _ = poll()
	assert.Equal(t, []string{"two"}, got)

	require.NoError(t, os.Truncate(path, 0))
	got, reset = poll()
	assert.True(t, reset)
	assert.Empty(t, got)
	appendLog(t, path, line("INFO", "fresh"))
	got, _ = poll()
	assert.Equal(t, []string{"fresh"}, got)

	require.NoError(t, os.Rename(path, path+".old"))
	require.NoError(t, os.WriteFile(path, []byte(line("INFO", "rotated-longer-than-the-old-file")), 0o600))
	got, reset = poll()
	assert.True(t, reset)
	assert.Equal(t, []string{"rotated-longer-than-the-old-file"}, got)

	for _, cursor := range []int64{10_000, 4} {
		_, reset, err := Follow(t.Context(), path, cursor, Query{})
		require.NoError(t, err)
		assert.True(t, reset)
	}
}

func TestFollowBatches(t *testing.T) {
	path := writeLog(t, strings.Repeat(line("INFO", "x"), streamBatch+3))
	follower, _, err := Follow(t.Context(), path, 1, Query{})
	require.NoError(t, err)
	first, _, more, err := follower.Poll(t.Context())
	require.NoError(t, err)
	assert.True(t, more)
	second, _, more, err := follower.Poll(t.Context())
	require.NoError(t, err)
	assert.False(t, more)
	assert.Equal(t, streamBatch+3, len(first)+len(second))
}
