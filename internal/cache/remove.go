package cache

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/storage"
)

// Hold keeps new jobs away while caches are renamed. It fails with an error that is ErrBusy when a job runs.
type Hold func(ctx context.Context) (release func(), err error)

// ErrBusy means that a job runs, so nothing may be renamed.
var ErrBusy = errors.New("jobs are running")

// setAside is a cache that was renamed and only waits to be deleted.
type setAside struct{ kind, name string }

func globalDir(cacheDir string) string { return filepath.Join(cacheDir, "global") }

// take calls hold; a nil hold means that the caller knows that no job runs.
func take(ctx context.Context, hold Hold) (func(), error) {
	if hold == nil {
		return func() {}, nil
	}
	return hold(ctx)
}

func logged(errs []error, err error) []error {
	logger.Warn("cache: clean-up goes on after an error", "error", err)
	return append(errs, err)
}

// leftovers lists the caches that an earlier pass renamed and did not delete.
func leftovers(cacheDir string) []setAside {
	var out []setAside
	for _, name := range storage.SetAsideLeftovers(globalDir(cacheDir)) {
		kind := strings.TrimPrefix(name, ".")
		kind = kind[:strings.LastIndex(kind, ".delete-")]
		if slices.Contains(config.CacheKinds, kind) {
			out = append(out, setAside{kind: kind, name: name})
		}
	}
	return out
}

// setAsideCaches renames the caches, so that a job that starts now gets new empty ones.
func setAsideCaches(cfgDir, cacheDir string, kinds []string) ([]setAside, []error) {
	var out []setAside
	var errs []error
	for _, kind := range kinds {
		// Checked again: the folder may have changed since it was measured.
		if err := verifyTargetContainmentAndNoSymlinks(cfgDir, cacheDir, filepath.Join("global", kind)); err != nil {
			errs = logged(errs, err)
			continue
		}
		name, err := storage.SetAside(globalDir(cacheDir), kind)
		if err != nil {
			errs = logged(errs, fmt.Errorf("clean %s cache: %w", kind, err))
			continue
		}
		out = append(out, setAside{kind: kind, name: name})
	}
	return out, errs
}

func removeSetAside(ctx context.Context, cfgDir, cacheDir string, list []setAside) ([]CleanedTarget, []error) {
	var out []CleanedTarget
	var errs []error
	for _, aside := range list {
		if err := ctx.Err(); err != nil {
			return out, logged(errs, err) // what is left is deleted at the next pass
		}
		rel := filepath.Join("global", aside.name)
		var freed int64
		err := verifyTargetContainmentAndNoSymlinks(cfgDir, cacheDir, rel)
		if err == nil {
			freed, err = storage.SafeRemoveAll(cacheDir, rel)
		}
		if err != nil {
			errs = logged(errs, fmt.Errorf("delete %s cache: %w", aside.kind, err))
		}
		out = append(out, CleanedTarget{
			Kind: aside.kind, Path: filepath.Join(globalDir(cacheDir), aside.kind),
			FreedBytes: freed, Deleted: err == nil,
		})
	}
	return out, errs
}
