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
	"strings"
	"text/tabwriter"
	"time"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/spf13/cobra"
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
		kindFlag               string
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

			// An empty value, from an unset variable, must not mean all kinds.
			if cmd.Flags().Changed("kind") && strings.TrimSpace(kindFlag) == "" {
				return errors.New("--kind needs a value: go-build, go-mod, npm or pnpm")
			}

			if dryRunFlag {
				warnCacheCleanDryRun(ctx, cfgDir, cmd.ErrOrStderr())
			}
			report, cleanErr := cache.Clean(ctx, cache.CleanOptions{
				ConfigDir:          cfgDir,
				DryRun:             dryRunFlag,
				Kind:               kindFlag,
				IncludeHostGoCache: includeHostGoCacheFlag,
				Hold:               cacheCleanHold(cfgDir),
			})
			if report == nil {
				return cleanErr
			}

			printFn := printCacheClean
			if jsonFlag {
				printFn = func(w io.Writer, r *cache.CleanReport) error { return writeIndentedJSON(w, r) }
			}
			return errors.Join(printFn(cmd.OutOrStdout(), report), cleanErr)
		},
	}

	cmd.Flags().BoolVar(&dryRunFlag, "dry-run", false, "show what would be cleaned without deleting files")
	cmd.Flags().StringVar(&kindFlag, "kind", "", "clean only one cache kind (go-build, go-mod, npm, pnpm)")
	cmd.Flags().BoolVar(&includeHostGoCacheFlag, "include-host-go-cache", false, "also run 'go clean -cache' for the host Go build cache")
	cmd.Flags().BoolVar(&jsonFlag, "json", false, "output result as JSON")

	return cmd
}

// busyDaemonError is cache.ErrBusy with the message for the user.
type busyDaemonError struct{ jobs int }

func (e busyDaemonError) Error() string {
	return fmt.Sprintf("cannot clean caches while daemon has %d active job(s) running; wait for jobs to finish or use --dry-run", e.jobs)
}

func (e busyDaemonError) Is(target error) bool { return target == cache.ErrBusy }

func cacheCleanHold(cfgDir string) cache.Hold {
	sockPath := filepath.Join(cfgDir, "daemon.sock")
	return func(ctx context.Context) (func(), error) {
		release, err := monitor.AcquireDaemonHold(ctx, sockPath, func() (bool, error) { return daemonLocked(cfgDir) })
		var busy *monitor.DaemonBusyError
		if errors.As(err, &busy) {
			return nil, busyDaemonError{jobs: busy.ActiveJobs}
		}
		if errors.Is(err, monitor.ErrDaemonLocked) {
			return nil, fmt.Errorf("cannot clean caches: daemon lock is held in %s but monitor socket %s is unreachable", cfgDir, sockPath)
		}
		return release, err
	}
}

// warnCacheCleanDryRun says when a real clean would be refused.
func warnCacheCleanDryRun(ctx context.Context, cfgDir string, errOut io.Writer) {
	sockPath := filepath.Join(cfgDir, "daemon.sock")
	var snap *monitor.Snapshot
	_, err := os.Lstat(sockPath)
	if !errors.Is(err, fs.ErrNotExist) {
		snapCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		snap, err = monitor.NewClient(sockPath).GetSnapshot(snapCtx)
	}
	switch {
	case err == nil && snap != nil && len(snap.ActiveJobs) > 0:
		fmt.Fprintf(errOut, "Warning: daemon has %d active job(s) running\n", len(snap.ActiveJobs))
	case monitor.IsMonitorUnreachable(err):
		if locked, lockErr := daemonLocked(cfgDir); lockErr != nil || locked {
			fmt.Fprintf(errOut, "Warning: daemon lock is held in %s and monitor socket is unreachable\n", cfgDir)
		}
	case err != nil:
		fmt.Fprintf(errOut, "Warning: cannot verify daemon job state (%v)\n", err)
	}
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
	fmt.Fprintln(tw, "KIND\tSTATE\tSIZE\tPATH")
	for _, t := range r.Targets {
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
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", t.Kind, state, formatHumanBytes(t.Bytes), t.Path)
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
		fmt.Fprintln(tw, "KIND\tBYTES\tPATH")
		for _, t := range r.Targets {
			kind := t.Kind
			if !t.Deleted && !r.DryRun {
				kind += " (not deleted)"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\n", kind, formatHumanBytes(t.FreedBytes), t.Path)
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
