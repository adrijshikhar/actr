package web

import (
	"context"
	"errors"
	"time"
)

// StorageManager measures and cleans up the files that actr leaves on this computer.
type StorageManager interface {
	// Status returns the last known sizes and starts a new scan in the background when they are old.
	Status(ctx context.Context) (StorageStatus, error)
	// CleanUp starts deleting the given items in the background.
	CleanUp(ctx context.Context, items []StorageItemID) error
	// SetSeparateCaches switches the own build caches of jobs on or off.
	SetSeparateCaches(ctx context.Context, on bool) error
}

type StorageItemID string

const (
	StorageJobFolders  StorageItemID = "job_folders"
	StorageActions     StorageItemID = "actions"
	StorageTools       StorageItemID = "tools"
	StorageBuildCaches StorageItemID = "build_caches"
	StorageDaemonLog   StorageItemID = "daemon_log"
)

var (
	ErrStorageBusy          = errors.New("a clean-up is already running")
	ErrStorageItem          = errors.New("unknown storage item")
	ErrStorageJobsRunning   = errors.New("jobs are running")
	ErrStorageDaemonUnknown = errors.New("cannot tell which jobs are running")
)

type StorageItem struct {
	ID    StorageItemID `json:"id"`
	Bytes int64         `json:"bytes"` // what a clean-up frees now: without folders of running jobs
	// Blocked is empty when the item can be cleaned up now, else "jobs_running" or "daemon_unknown".
	Blocked string `json:"blocked"`
}

type StorageCleanUp struct {
	State      string          `json:"state"` // "running", "done" or "failed"
	Items      []StorageItemID `json:"items"`
	FreedBytes int64           `json:"freed_bytes"`
	Failed     int             `json:"failed"` // folders or files that could not be deleted
	Error      string          `json:"error,omitempty"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
}

type StorageStatus struct {
	State       string          `json:"state"` // "scanning" or "ready"; while scanning the sizes are the old ones
	ScannedAt   *time.Time      `json:"scanned_at"`
	TotalBytes  int64           `json:"total_bytes"` // everything found, also what cannot be cleaned up now
	JobsRunning int             `json:"jobs_running"`
	Items       []StorageItem   `json:"items"` // always the five items, in the order of the constants
	CleanUp     *StorageCleanUp `json:"clean_up"`
	// SeparateCaches is null when the config file cannot be read.
	SeparateCaches *bool `json:"separate_caches"`
}

// LimitsManager reads and writes how much history actr keeps.
type LimitsManager interface {
	Limits(ctx context.Context) (RetentionLimits, error)
	// Preview counts the finished runs that the limits would delete. It changes nothing.
	Preview(ctx context.Context, limits RetentionLimits) (int, error)
	// Save writes the limits, applies them to the running daemon and deletes what is above them.
	// cacheGB is the limit of the build caches: nil leaves it as it is, 0 removes it.
	// With nil limits only the cache limit is written and no history is deleted.
	Save(ctx context.Context, limits *RetentionLimits, cacheGB *int64) (SavedLimits, error)
}

var ErrLimitsInvalid = errors.New("invalid limit")

type RetentionLimits struct {
	MaxRuns       int   `json:"max_runs"`
	MaxLogMB      int64 `json:"max_log_mb"`
	MaxMetricDays int   `json:"max_metric_days"`
	// MaxCacheGB is the limit of the build caches; 0 means none.
	MaxCacheGB int64 `json:"max_cache_gb,omitempty"`
}

type SavedLimits struct {
	RetentionLimits
	DeletedRuns int `json:"deleted_runs"`
	// RestartNeeded is true when a running daemon did not take the new limits.
	RestartNeeded bool `json:"restart_needed"`
	// PruneFailed is true when the limits are saved but old runs or metrics could not be deleted.
	PruneFailed bool `json:"prune_failed,omitempty"`
}

// UpdateManager looks for a new version and installs it.
type UpdateManager interface {
	Status(ctx context.Context) (UpdateStatus, error)
	// Check looks for a new version now and waits for the answer.
	Check(ctx context.Context) (UpdateStatus, error)
	// Install starts the update in the background, at once or when no job runs.
	Install(ctx context.Context, whenIdle bool) error
	// Cancel stops an update that still waits for jobs.
	Cancel(ctx context.Context) error
	SetPolicy(ctx context.Context, policy UpdatePolicy) error
}

type UpdatePolicy string

const (
	UpdateAsk     UpdatePolicy = "ask"
	UpdateIdle    UpdatePolicy = "idle"
	UpdateNightly UpdatePolicy = "nightly"
)

var (
	ErrUpdateBusy     = errors.New("an update is already in progress")
	ErrUpdateNone     = errors.New("there is no new version")
	ErrUpdateBlocked  = errors.New("this installation cannot update itself")
	ErrUpdateNoCancel = errors.New("the update is no longer waiting")
	ErrUpdatePolicy   = errors.New("unknown update setting")
	ErrUpdateCheck    = errors.New("could not look for a new version")
)

type UpdateStatus struct {
	Current    string     `json:"current"` // without a leading v
	Latest     string     `json:"latest"`  // empty until the first check
	Available  bool       `json:"available"`
	CheckedAt  *time.Time `json:"checked_at"`
	ReleaseURL string     `json:"release_url"`
	// State is "idle", "waiting" (for jobs), "installing", "restarting" or "failed".
	State       string `json:"state"`
	JobsRunning int    `json:"jobs_running"`
	Error       string `json:"error"` // one plain sentence, only with "failed"
	// Blocked is empty when the page can install updates, else "development", "not_writable" or "unsupported".
	Blocked string       `json:"blocked"`
	Command string       `json:"command"` // what to run by hand instead
	Policy  UpdatePolicy `json:"policy"`
	// RestartByHand is true when a daemon runs that the service does not manage.
	RestartByHand bool `json:"restart_by_hand"`
}
