package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runnerEventTestStore(t testing.TB) *history.SQLiteStore {
	t.Helper()
	store, err := history.NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func insertRunnerEvent(t testing.TB, store *history.SQLiteStore, runner, level, message string) {
	t.Helper()
	_, err := store.RecordRunnerEvent(context.Background(), history.RunnerEvent{
		Runner: runner, Level: level, Message: message,
	})
	require.NoError(t, err)
}

func requestRunnerEvents(t *testing.T, server *Server, params string) history.RunnerEventPage {
	t.Helper()
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://localhost/api/runner-events?"+params, nil))
	require.Equal(t, http.StatusOK, response.Code)
	var page history.RunnerEventPage
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &page))
	return page
}

func TestRunnerEventListPagesUnderConcurrentAppends(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.db")
	reader, err := history.NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = reader.Close() }()
	writer, err := history.NewRunnerEventWriter(dbPath)
	require.NoError(t, err)
	defer func() { _ = writer.Close() }()
	for i := range 5 {
		insertRunnerEvent(t, writer, "runner", "info", strconv.Itoa(i+1))
	}
	server := NewServer(ServerConfig{RunnerEvents: reader})
	latest := requestRunnerEvents(t, server, "limit=2")
	require.Len(t, latest.Events, 2)
	assert.Equal(t, int64(4), latest.Events[0].ID)
	assert.Equal(t, int64(5), latest.Events[1].ID)
	assert.True(t, latest.HasMore)

	for i := range 3 {
		insertRunnerEvent(t, writer, "runner", "info", strconv.Itoa(i+6))
	}
	older := requestRunnerEvents(t, server, "before=4&limit=2")
	require.Len(t, older.Events, 2)
	assert.Equal(t, int64(2), older.Events[0].ID)
	assert.Equal(t, int64(3), older.Events[1].ID)
	assert.True(t, older.HasMore)

	newer := requestRunnerEvents(t, server, "after=5&limit=2")
	require.Len(t, newer.Events, 2)
	assert.Equal(t, int64(6), newer.Events[0].ID)
	assert.Equal(t, int64(7), newer.Events[1].ID)
	assert.True(t, newer.HasMore)
	last := requestRunnerEvents(t, server, "after=7&limit=2")
	require.Len(t, last.Events, 1)
	assert.Equal(t, int64(8), last.Events[0].ID)
	assert.False(t, last.HasMore)
}

func TestRunnerEventListFiltersAndValidation(t *testing.T) {
	store := runnerEventTestStore(t)
	insertRunnerEvent(t, store, "runner", "info", "Café 30%_FULL")
	insertRunnerEvent(t, store, "runner", "warning", "Café 30%_FULL")
	insertRunnerEvent(t, store, "runner", "error", "Café 20%_FULL")
	insertRunnerEvent(t, store, "runner", "error", "Café 30xyzAFULL")
	insertRunnerEvent(t, store, "other", "error", "Café 30%_FULL")
	server := NewServer(ServerConfig{RunnerEvents: store})
	page := requestRunnerEvents(t, server, "runner=runner&level=warning&q="+url.QueryEscape("CAFÉ 30%_full"))
	require.Len(t, page.Events, 1)
	assert.Equal(t, "warning", page.Events[0].Level)
	page = requestRunnerEvents(t, server, "runner=runner&level=warning&q="+url.QueryEscape("%_full"))
	require.Len(t, page.Events, 1)
	assert.Equal(t, "warning", page.Events[0].Level)
	for _, level := range []string{"info", "error"} {
		page = requestRunnerEvents(t, server, "runner=runner&level="+level)
		require.NotEmpty(t, page.Events, level)
		for _, event := range page.Events {
			assert.Equal(t, level, event.Level)
		}
	}
	for _, params := range []string{"limit=0", "limit=501", "limit=", "limit=1&limit=2", "before=bad", "after=-1", "before=3&after=1", "level=verbose", "q=%invalid"} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://localhost/api/runner-events?"+params, nil))
		assert.Equal(t, http.StatusBadRequest, response.Code, params)
	}
}

func TestRunnerEventAuthAndOrigin(t *testing.T) {
	server := NewServer(ServerConfig{RunnerEvents: runnerEventTestStore(t), PublicURL: "https://a.example"})
	key := newKey(t, server, "boss", webauth.Admin)
	for _, path := range []string{"", "/stream"} {
		req := httptest.NewRequest(http.MethodGet, "http://localhost/api/runner-events"+path, nil)
		response := httptest.NewRecorder()
		server.ServeHTTP(response, req)
		assert.Equal(t, http.StatusUnauthorized, response.Code)

		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Origin", "http://foreign.example")
		response = httptest.NewRecorder()
		server.ServeHTTP(response, req)
		assert.Equal(t, http.StatusForbidden, response.Code)
	}
}

func readEventFrame(t *testing.T, reader *bufio.Reader) (string, history.RunnerEvent) {
	t.Helper()
	line, err := reader.ReadString('\n')
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(line, "id: "))
	cursor := strings.TrimSpace(strings.TrimPrefix(line, "id: "))
	line, err = reader.ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "event: runner-event\n", line)
	line, err = reader.ReadString('\n')
	require.NoError(t, err)
	var event history.RunnerEvent
	require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event))
	line, err = reader.ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "\n", line)
	return cursor, event
}

func openEventStream(t *testing.T, server *httptest.Server, headers http.Header) (context.CancelFunc, *bufio.Reader) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/runner-events/stream?cursor=1&level=warning", nil)
	require.NoError(t, err)
	request.Header = headers
	response, err := server.Client().Do(request)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	require.Equal(t, http.StatusOK, response.StatusCode)
	reader := bufio.NewReader(response.Body)
	line, err := reader.ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, ": connected\n", line)
	line, err = reader.ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "\n", line)
	return cancel, reader
}

func TestRunnerEventStreamReplaysNewAndRepeatedRows(t *testing.T) {
	store := runnerEventTestStore(t)
	insertRunnerEvent(t, store, "one", "warning", "closed")
	server := httptest.NewServer(NewServer(ServerConfig{RunnerEvents: store}))
	defer server.Close()

	cancel, first := openEventStream(t, server, nil)
	defer cancel()
	insertRunnerEvent(t, store, "two", "warning", "unreachable")
	cursor, event := readEventFrame(t, first)
	assert.Equal(t, int64(2), event.ID)
	cancel()

	insertRunnerEvent(t, store, "one", "warning", "closed")
	insertRunnerEvent(t, store, "one", "info", "excluded")
	insertRunnerEvent(t, store, "three", "warning", "closed")
	cancelAgain, second := openEventStream(t, server, http.Header{"Last-Event-Id": {cursor}})
	defer cancelAgain()
	_, event = readEventFrame(t, second)
	assert.Equal(t, int64(1), event.ID)
	assert.Equal(t, 2, event.Count)
	_, event = readEventFrame(t, second)
	assert.Equal(t, "three", event.Runner)
	assert.Equal(t, 1, event.Count)
}

func TestStepLogCanUseRunLogTailAndRangeLimits(t *testing.T) {
	store := &mockTailRunStore{mockRunStore: &mockRunStore{
		runs: []*history.RunRecord{{ID: "job"}},
		logs: map[string][]string{"build": {"one", "two", "three", "four"}},
	}}
	server := NewServer(ServerConfig{RunStore: store})
	for _, tc := range []struct {
		params string
		want   []string
	}{
		{"tail=1&max_lines=2", []string{"three", "four"}},
		{"offset=1&max_lines=2", []string{"two", "three"}},
	} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://localhost/api/runs/job/logs?step_id=build&"+tc.params, nil))
		require.Equal(t, http.StatusOK, response.Code)
		var body LogsResponse
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
		assert.Equal(t, tc.want, body.Logs)
		assert.True(t, body.Truncated)
	}
	assert.Equal(t, []string{"build:3"}, store.tailCalls)
	assert.Equal(t, 1, store.fullCalls)
}

func BenchmarkRunnerEventPage50K(b *testing.B) {
	store := runnerEventTestStore(b)
	for i := range 50000 {
		level := "warning"
		if i%3 == 0 {
			level = "info"
		}
		insertRunnerEvent(b, store, fmt.Sprintf("runner-%d", i%5), level, fmt.Sprintf("Runner event %d", i))
	}
	server := NewServer(ServerConfig{RunnerEvents: store})
	cases := map[string]string{
		"newest":          "/api/runner-events?limit=150",
		"before":          "/api/runner-events?before=25000&limit=50",
		"filtered":        "/api/runner-events?runner=runner-2&level=warning&q=event&limit=150",
		"search-no-match": "/api/runner-events?level=warning&limit=150&q=absent",
	}
	for name, path := range cases {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				response := httptest.NewRecorder()
				server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil))
				require.Equal(b, http.StatusOK, response.Code)
			}
		})
	}
}
