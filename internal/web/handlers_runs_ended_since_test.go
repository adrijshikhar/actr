package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/stretchr/testify/require"
)

type endedSinceRunStore struct {
	mockRunStore
	cutoff time.Time
	filter string
}

func (s *endedSinceRunStore) GetRunsEndedSince(_ context.Context, _, _ int, _, status, _ string, cutoff time.Time) ([]*history.RunRecord, int, error) {
	s.cutoff = cutoff
	s.filter = status
	return nil, 137, nil
}

func TestRunsEndedSinceRequest(t *testing.T) {
	store := &endedSinceRunStore{}
	server := NewServer(ServerConfig{RunStore: store})

	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/runs?ended_since=yesterday", nil))
	require.Equal(t, http.StatusBadRequest, response.Code)

	response = httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/runs?status=failed&limit=1&ended_since=2027-01-01T12%3A00%3A00.123Z", nil))
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"runs":[],"total":137,"limit":1,"offset":0}`, response.Body.String())
	require.Equal(t, time.Date(2027, 1, 1, 12, 0, 0, 123000000, time.UTC), store.cutoff)
	require.Equal(t, "failed", store.filter)
}
