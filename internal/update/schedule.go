package update

import (
	"context"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/web"
)

const (
	nightlyHour = 3
	checkEvery  = 24 * time.Hour
	retryEvery  = time.Hour
)

func today(t time.Time) string { return t.Local().Format(time.DateOnly) }

// Background looks for new versions and installs them as the policy says, until the context ends.
// shortcut: this runs only while the dashboard runs; move it into the daemon if updates must happen without it.
func (m *Manager) Background() {
	if m.inst.blocked == "development" {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-m.ctx.Done():
				return
			case now := <-ticker.C:
				m.tick(now)
			}
		}
	}()
}

func (m *Manager) tick(now time.Time) {
	if m.checkDue(now) {
		ctx, cancel := context.WithTimeout(m.ctx, checkTimeout)
		defer cancel()
		if _, err := m.Check(ctx); err != nil {
			logger.Warn("update: daily check failed", "error", err)
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	latest := m.set.Latest
	if latest == m.failedVersion && today(now) == m.failedOn {
		return
	}
	switch m.set.Policy {
	case web.UpdateIdle:
		if latest == m.skipped {
			return
		}
	case web.UpdateNightly:
		if now.Local().Hour() != nightlyHour || m.nightlyOn == today(now) {
			return
		}
		m.nightlyOn = today(now)
	default:
		return
	}
	// "No new version", "busy" and "blocked" are the normal reasons not to start.
	_ = m.startLocked(true)
}

func (m *Manager) checkDue(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.set.CheckedAt != nil && now.Sub(*m.set.CheckedAt) < checkEvery {
		return false
	}
	if now.Sub(m.triedCheck).Abs() < retryEvery {
		return false
	}
	m.triedCheck = now
	return true
}
