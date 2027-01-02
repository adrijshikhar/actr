package web

import (
	"context"
	"errors"
)

// CacheManager inspects and cleans opt-in isolated runner caches.
type CacheManager interface {
	Status(ctx context.Context) (CacheStatus, error)
	Clean(ctx context.Context, req CacheCleanRequest) (CacheCleanResult, error)
}

var (
	ErrCacheBusy           = errors.New("a cache clean is already running")
	ErrCacheJobsRunning    = errors.New("jobs are running")
	ErrCacheInvalidRequest = errors.New("invalid cache clean request")
	ErrCacheDaemonUnknown  = errors.New("cannot tell which jobs are running")
)

type CacheTargetStatus struct {
	Kind     string `json:"kind"`
	Scope    string `json:"scope"`
	Repo     string `json:"repo,omitempty"`
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Symlink  bool   `json:"symlink,omitempty"`
	Bytes    int64  `json:"bytes"`
	Isolated bool   `json:"isolated"`
}

type CacheHostHint struct {
	Kind   string `json:"kind"`
	EnvVar string `json:"env_var"`
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Bytes  int64  `json:"bytes"`
}

type CacheStatus struct {
	ConfigDir       string              `json:"config_dir"`
	CacheDir        string              `json:"cache_dir"`
	MultiRepo       bool                `json:"multi_repo"`
	Isolate         bool                `json:"isolate"`
	Targets         []CacheTargetStatus `json:"targets"`
	TotalCacheBytes int64               `json:"total_cache_bytes"`
	StaleWorkDirs   int                 `json:"stale_work_dirs"`
	StaleWorkBytes  int64               `json:"stale_work_bytes"`
	DaemonLogPath   string              `json:"daemon_log_path"`
	DaemonLogBytes  int64               `json:"daemon_log_bytes"`
	HistoryDBPath   string              `json:"history_db_path"`
	HistoryDBBytes  int64               `json:"history_db_bytes"`
	HostHints       []CacheHostHint     `json:"host_hints,omitempty"`
}

type CacheCleanRequest struct {
	DryRun             bool   `json:"dry_run,omitempty"`
	Repo               string `json:"repo,omitempty"`
	Kind               string `json:"kind,omitempty"`
	All                bool   `json:"all,omitempty"`
	IncludeHostGoCache bool   `json:"include_host_go_cache,omitempty"`
}

type CacheCleanedTarget struct {
	Kind       string `json:"kind"`
	Scope      string `json:"scope"`
	Repo       string `json:"repo,omitempty"`
	Path       string `json:"path"`
	FreedBytes int64  `json:"freed_bytes"`
	Deleted    bool   `json:"deleted"`
	DryRun     bool   `json:"dry_run,omitempty"`
}

type CacheCleanResult struct {
	ConfigDir       string               `json:"config_dir"`
	CacheDir        string               `json:"cache_dir"`
	DryRun          bool                 `json:"dry_run"`
	Targets         []CacheCleanedTarget `json:"targets"`
	TotalFreedBytes int64                `json:"total_freed_bytes"`
	HostGoCleaned   bool                 `json:"host_go_cleaned,omitempty"`
	HostGoBytes     int64                `json:"host_go_bytes,omitempty"`
}
