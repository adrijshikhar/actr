package history

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSQLiteStore_TelemetryPersistenceAndPruning(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.db")
	store, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	base := time.Now().UTC().Add(-2 * time.Hour)
	battZero := 0
	charging := false

	// Sample 1: idle host sample (empty runID) with BatteryPercent=0 (distinct from nil!)
	require.NoError(t, store.RecordTelemetrySample("", "", &monitor.TelemetrySample{
		Timestamp:            base,
		HostCPU:              12.5,
		HostTempCelsius:      41.2,
		ThermalZone:          "soc",
		BatteryPercent:       &battZero,
		BatteryCharging:      &charging,
		CPUFreqMHz:           1400,
		CPUHWMaxMHz:          2800,
		CPUThrottleRatio:     0.25,
		CgroupThrottledCount: 3,
		CgroupThrottledSec:   0.45,
	}))

	// Sample 2 & 3: job samples with high uint64 counter overflow clamp check
	require.NoError(t, store.RecordTelemetrySample("run-1", "repo-a", &monitor.TelemetrySample{
		Timestamp:        base.Add(30 * time.Minute),
		ActiveStepName:   "build",
		StepCPU:          85.0,
		StepRSSBytes:     256 * 1024 * 1024,
		NetRxRate:        1024,
		NetTxRate:        512,
		DiskWriteRate:    4096,
		StepDiskReadRate: 8192,
		DiskWrittenBytes: math.MaxUint64, // must clamp to MaxInt64, not wrap negative
	}))
	require.NoError(t, store.RecordTelemetrySample("run-1", "repo-a", &monitor.TelemetrySample{
		Timestamp:       base.Add(90 * time.Minute),
		ActiveStepName:  "test",
		StepCPU:         62.0,
		HostTempCelsius: 67.8,
	}))

	runSamples, err := store.GetRunTelemetry("run-1", 0)
	require.NoError(t, err)
	require.Len(t, runSamples, 2)
	assert.Equal(t, "build", runSamples[0].ActiveStepName)
	assert.Equal(t, uint64(math.MaxInt64), runSamples[0].DiskWrittenBytes)
	assert.Nil(t, runSamples[0].BatteryPercent)
	assert.Equal(t, "test", runSamples[1].ActiveStepName)
	assert.InDelta(t, 67.8, runSamples[1].HostTempCelsius, 0.01)

	limited, err := store.GetRunTelemetry("run-1", 1)
	require.NoError(t, err)
	require.Len(t, limited, 1)
	assert.Equal(t, "test", limited[0].ActiveStepName)

	recent, err := store.GetRecentTelemetry(10)
	require.NoError(t, err)
	require.Len(t, recent, 3)
	require.NotNil(t, recent[0].BatteryPercent)
	assert.Equal(t, 0, *recent[0].BatteryPercent)
	require.NotNil(t, recent[0].BatteryCharging)
	assert.False(t, *recent[0].BatteryCharging)

	// Prune by count keeps the newest 2 rows
	pruned, err := store.PruneTelemetry(2, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, pruned)

	afterCount, err := store.GetRecentTelemetry(10)
	require.NoError(t, err)
	assert.Len(t, afterCount, 2)

	// Prune by age deletes samples older than 1 hour
	prunedAge, err := store.PruneTelemetry(0, 1*time.Hour)
	require.NoError(t, err)
	assert.Equal(t, 1, prunedAge)

	afterAge, err := store.GetRecentTelemetry(10)
	require.NoError(t, err)
	require.Len(t, afterAge, 1)
	assert.Equal(t, "test", afterAge[0].ActiveStepName)
}
