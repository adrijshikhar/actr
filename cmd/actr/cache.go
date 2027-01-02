package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/spf13/cobra"
)

var (
	cacheCleanHoldTTL           = 60 * time.Second
	cacheCleanHoldRenewInterval = 20 * time.Second
	cacheCleanCallTimeout       = 2 * time.Second
)

func newCacheCmd() *cobra.Command {
	var configDirFlag string

	cmd := &cobra.Command{
		Use:   "cache",
		Short: "Inspect and clean isolated runner caches",
	}

	cmd.PersistentFlags().StringVar(&configDirFlag, "config-dir", config.DefaultConfigDir(), "path to configuration directory")
	_ = cmd.MarkFlagDirname("config-dir")

	cmd.AddCommand(newCacheStatusCmd(&configDirFlag))
	cmd.AddCommand(newCacheCleanCmd(&configDirFlag))

	return cmd
}

func newCacheStatusCmd(configDirFlag *string) *cobra.Command {
	var jsonFlag bool

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show runner cache, work directory, and log disk usage",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir := resolveConfigDir(*configDirFlag, cmd.Flags().Changed("config-dir"))
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}

			var running []*monitor.JobInfo
			snapCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			snap, err := monitor.NewClient(filepath.Join(cfgDir, "daemon.sock")).GetSnapshot(snapCtx)
			cancel()
			if err == nil && snap != nil {
				running = snap.ActiveJobs
			}

			report, err := cache.Status(ctx, cache.StatusOptions{
				ConfigDir:   cfgDir,
				RunningJobs: running,
			})
			if err != nil {
				return err
			}

			if jsonFlag {
				return writeIndentedJSON(cmd.OutOrStdout(), report)
			}
			return printCacheStatus(cmd.OutOrStdout(), report)
		},
	}

	cmd.Flags().BoolVar(&jsonFlag, "json", false, "output status as JSON")
	return cmd
}

func newCacheCleanCmd(configDirFlag *string) *cobra.Command {
	var (
		dryRunFlag             bool
		repoFlag               string
		kindFlag               string
		allFlag                bool
		includeHostGoCacheFlag bool
		jsonFlag               bool
	)

	cmd := &cobra.Command{
		Use:   "clean",
		Short: "Clean configured actr runner caches",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir := resolveConfigDir(*configDirFlag, cmd.Flags().Changed("config-dir"))
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}

			releaseHold, err := ensureDaemonSafeForCacheClean(ctx, cfgDir, dryRunFlag, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if releaseHold != nil {
				defer releaseHold()
			}

			report, err := cache.Clean(ctx, cache.CleanOptions{
				ConfigDir:          cfgDir,
				DryRun:             dryRunFlag,
				Repo:               repoFlag,
				Kind:               kindFlag,
				All:                allFlag,
				IncludeHostGoCache: includeHostGoCacheFlag,
			})
			if err != nil {
				return err
			}

			if jsonFlag {
				return writeIndentedJSON(cmd.OutOrStdout(), report)
			}
			return printCacheClean(cmd.OutOrStdout(), report)
		},
	}

	cmd.Flags().BoolVar(&dryRunFlag, "dry-run", false, "show what would be cleaned without deleting files")
	cmd.Flags().StringVar(&repoFlag, "repo", "", "clean per-repo caches only for this repository alias")
	cmd.Flags().StringVar(&kindFlag, "kind", "", "clean only one cache kind (go-build, go-mod, cargo, npm, pnpm)")
	cmd.Flags().BoolVar(&allFlag, "all", false, "include all cache kinds and any discovered per-repo caches")
	cmd.Flags().BoolVar(&includeHostGoCacheFlag, "include-host-go-cache", false, "also run 'go clean -cache' for the host Go build cache")
	cmd.Flags().BoolVar(&jsonFlag, "json", false, "output result as JSON")

	return cmd
}

func ensureDaemonSafeForCacheClean(ctx context.Context, cfgDir string, dryRun bool, errOut io.Writer) (func(), error) {
	sockPath := filepath.Join(cfgDir, "daemon.sock")
	if _, statErr := os.Lstat(sockPath); errors.Is(statErr, fs.ErrNotExist) {
		return checkDaemonLockForCacheClean(cfgDir, sockPath, dryRun, errOut)
	}

	client := monitor.NewClient(sockPath)

	snapCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	snap, err := client.GetSnapshot(snapCtx)
	cancel()

	if err == nil {
		if snap != nil && len(snap.ActiveJobs) > 0 {
			if dryRun {
				fmt.Fprintf(errOut, "Warning: daemon has %d active job(s) running\n", len(snap.ActiveJobs))
				return nil, nil
			}
			return nil, fmt.Errorf("cannot clean caches while daemon has %d active job(s) running; wait for jobs to finish or use --dry-run", len(snap.ActiveJobs))
		}
		if dryRun {
			return nil, nil
		}

		holdCtx, holdCancel := context.WithTimeout(ctx, cacheCleanCallTimeout)
		active, _, holdErr := client.SetHold(holdCtx, cacheCleanHoldTTL)
		holdCancel()
		if holdErr != nil {
			if errors.Is(holdErr, monitor.ErrHoldUnsupported) {
				return nil, nil
			}
			return nil, fmt.Errorf("hold daemon before cache cleanup: %w", holdErr)
		}

		releaseImmediate := func() {
			relCtx, relCancel := context.WithTimeout(context.Background(), cacheCleanCallTimeout)
			defer relCancel()
			_ = client.ReleaseHold(relCtx)
		}
		if active > 0 {
			releaseImmediate()
			return nil, fmt.Errorf("cannot clean caches while daemon has %d active job(s) running", active)
		}

		recheckCtx, recheckCancel := context.WithTimeout(ctx, cacheCleanCallTimeout)
		snap2, err2 := client.GetSnapshot(recheckCtx)
		recheckCancel()
		if err2 != nil {
			releaseImmediate()
			return nil, fmt.Errorf("re-check daemon state before cleanup: %w", err2)
		}
		if snap2 != nil && len(snap2.ActiveJobs) > 0 {
			releaseImmediate()
			return nil, fmt.Errorf("cannot clean caches: %d active job(s) started while preparing cleanup", len(snap2.ActiveJobs))
		}
		return keepCacheCleanHold(ctx, client), nil
	}

	if isMonitorUnreachable(err) {
		return checkDaemonLockForCacheClean(cfgDir, sockPath, dryRun, errOut)
	}

	if dryRun {
		fmt.Fprintf(errOut, "Warning: cannot verify daemon job state (%v)\n", err)
		return nil, nil
	}
	return nil, fmt.Errorf("cannot verify daemon job state: %w", err)
}

func keepCacheCleanHold(ctx context.Context, client *monitor.Client) func() {
	renewCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	ttl := cacheCleanHoldTTL
	interval := cacheCleanHoldRenewInterval
	if interval <= 0 {
		interval = 20 * time.Second
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-ticker.C:
				callCtx, cancel := context.WithTimeout(renewCtx, cacheCleanCallTimeout)
				_, _, err := client.SetHold(callCtx, ttl)
				cancel()
				if err != nil && renewCtx.Err() == nil {
					logger.Warn("cache clean: failed to renew daemon hold", "error", err)
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			stop()
			<-done
			relCtx, relCancel := context.WithTimeout(context.Background(), cacheCleanCallTimeout)
			defer relCancel()
			if err := client.ReleaseHold(relCtx); err != nil && !isMonitorUnreachable(err) {
				logger.Warn("cache clean: failed to release daemon hold", "error", err)
			}
		})
	}
}

func checkDaemonLockForCacheClean(cfgDir, sockPath string, dryRun bool, errOut io.Writer) (func(), error) {
	locked, lockErr := daemonLocked(cfgDir)
	if lockErr != nil || locked {
		if dryRun {
			fmt.Fprintf(errOut, "Warning: daemon lock is held in %s and monitor socket is unreachable\n", cfgDir)
			return nil, nil
		}
		if lockErr != nil {
			return nil, fmt.Errorf("check daemon lock in %s: %w", cfgDir, lockErr)
		}
		return nil, fmt.Errorf("cannot clean caches: daemon lock is held in %s but monitor socket %s is unreachable", cfgDir, sockPath)
	}
	return nil, nil
}

func isMonitorUnreachable(err error) bool {
	return errors.Is(err, fs.ErrNotExist) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.Errno(10061))
}

func printCacheStatus(w io.Writer, r *cache.StatusReport) error {
	isolation := "disabled"
	if r.Isolate {
		isolation = "enabled"
	}
	fmt.Fprintf(w, "Config dir: %s\n", r.ConfigDir)
	fmt.Fprintf(w, "Cache dir:  %s\n", r.CacheDir)
	fmt.Fprintf(w, "Isolation:  %s\n\n", isolation)

	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "KIND\tSCOPE\tSTATE\tSIZE\tPATH")
	for _, t := range r.Targets {
		scope := t.Scope
		if t.Repo != "" {
			scope = "repo:" + t.Repo
		}
		state := "missing"
		if t.Symlink {
			state = "symlink (skipped)"
		} else if t.Exists {
			if t.Isolated {
				state = "isolated"
			} else {
				state = "present"
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", t.Kind, scope, state, formatHumanBytes(t.Bytes), t.Path)
	}
	_ = tw.Flush()

	fmt.Fprintf(w, "\nTotal runner cache: %s\n", formatHumanBytes(r.TotalCacheBytes))
	fmt.Fprintf(w, "Stale _work dirs:   %d (%s)\n", r.StaleWorkDirs, formatHumanBytes(r.StaleWorkBytes))
	fmt.Fprintf(w, "Daemon log:         %s (%s)\n", formatHumanBytes(r.DaemonLogBytes), r.DaemonLogPath)
	fmt.Fprintf(w, "History DB:         %s (%s)\n", formatHumanBytes(r.HistoryDBBytes), r.HistoryDBPath)

	if len(r.HostHints) > 0 {
		fmt.Fprintln(w, "\nHost Go caches (read-only hints; isolation is off):")
		hw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		fmt.Fprintln(hw, "ENV\tSIZE\tPATH")
		for _, h := range r.HostHints {
			sizeStr := "missing"
			if h.Exists {
				sizeStr = formatHumanBytes(h.Bytes)
			}
			fmt.Fprintf(hw, "%s\t%s\t%s\n", h.EnvVar, sizeStr, h.Path)
		}
		_ = hw.Flush()
		fmt.Fprintln(w, "Tip: run 'actr cache clean --include-host-go-cache' to run 'go clean -cache', or set cache.isolate: true in config.yaml.")
	}
	return nil
}

func printCacheClean(w io.Writer, r *cache.CleanReport) error {
	action := "Cleaned"
	if r.DryRun {
		action = "Dry run (would clean)"
	}
	fmt.Fprintf(w, "%s cache dir: %s\n", action, r.CacheDir)
	if len(r.Targets) == 0 && !r.HostGoCleaned && r.HostGoBytes == 0 {
		fmt.Fprintln(w, "No matching cache directories found.")
		return nil
	}
	if len(r.Targets) > 0 {
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "KIND\tSCOPE\tBYTES\tPATH")
		for _, t := range r.Targets {
			scope := t.Scope
			if t.Repo != "" {
				scope = "repo:" + t.Repo
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", t.Kind, scope, formatHumanBytes(t.FreedBytes), t.Path)
		}
		_ = tw.Flush()
	}
	if r.HostGoCleaned {
		fmt.Fprintf(w, "Host Go build cache ('go clean -cache'): freed %s\n", formatHumanBytes(r.HostGoBytes))
	} else if r.DryRun && r.HostGoBytes > 0 {
		fmt.Fprintf(w, "Host Go build cache (would run 'go clean -cache'): %s\n", formatHumanBytes(r.HostGoBytes))
	}
	fmt.Fprintf(w, "Total: %s\n", formatHumanBytes(r.TotalFreedBytes))
	return nil
}

func writeIndentedJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func formatHumanBytes(b int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.2f GiB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.2f MiB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.1f KiB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
