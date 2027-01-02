package main

import (
	"time"

	"github.com/adrijshikhar/actr/internal/supervisor"
)

// maintenanceSchedule says when the one-repository loop cleans up: at the first round, after each
// job, and else every supervisor.MaintenanceInterval.
type maintenanceSchedule struct{ last time.Time }

// due reports whether it is time, and if so counts now as the last clean-up.
func (s *maintenanceSchedule) due(now time.Time) bool {
	if !s.last.IsZero() && now.Sub(s.last) < supervisor.MaintenanceInterval {
		return false
	}
	s.last = now
	return true
}

func (s *maintenanceSchedule) jobDone() { s.last = time.Time{} }
