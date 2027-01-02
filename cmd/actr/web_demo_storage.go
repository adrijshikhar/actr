package main

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/web"
)

// demoStorageManager keeps made-up sizes in memory and deletes nothing.
type demoStorageManager struct {
	mu       sync.Mutex
	duration time.Duration
	items    []web.StorageItem
	cleanUp  *web.StorageCleanUp
	separate bool
}

func newDemoStorageManager() web.StorageManager {
	return &demoStorageManager{duration: 2 * time.Second, separate: true, items: []web.StorageItem{
		{ID: web.StorageJobFolders, Bytes: 2_200_000_000},
		{ID: web.StorageActions, Bytes: 310_000_000},
		{ID: web.StorageTools, Bytes: 1_500_000_000},
		{ID: web.StorageBuildCaches, Bytes: 3_400_000_000},
		{ID: web.StorageDaemonLog, Bytes: 117_000_000},
	}}
}

func (d *demoStorageManager) Status(context.Context) (web.StorageStatus, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	status := web.StorageStatus{State: "ready", ScannedAt: &now, Items: slices.Clone(d.items)}
	separate := d.separate
	status.SeparateCaches = &separate
	for _, item := range d.items {
		status.TotalBytes += item.Bytes
	}
	if d.cleanUp != nil {
		c := *d.cleanUp
		status.CleanUp = &c
	}
	return status, nil
}

func (d *demoStorageManager) SetSeparateCaches(_ context.Context, on bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.separate = on
	return nil
}

func (d *demoStorageManager) CleanUp(_ context.Context, items []web.StorageItemID) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	known := func(id web.StorageItemID) bool {
		return slices.ContainsFunc(d.items, func(item web.StorageItem) bool { return item.ID == id })
	}
	if len(items) == 0 || slices.ContainsFunc(items, func(id web.StorageItemID) bool { return !known(id) }) {
		return web.ErrStorageItem
	}
	if d.cleanUp != nil && d.cleanUp.State == "running" {
		return web.ErrStorageBusy
	}
	items = slices.Clone(items)
	d.cleanUp = &web.StorageCleanUp{State: "running", Items: items}
	time.AfterFunc(d.duration, func() { d.finish(items) })
	return nil
}

func (d *demoStorageManager) finish(items []web.StorageItemID) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	done := web.StorageCleanUp{State: "done", Items: items, FinishedAt: &now}
	for i := range d.items {
		if slices.Contains(items, d.items[i].ID) {
			done.FreedBytes += d.items[i].Bytes
			d.items[i].Bytes = 0
		}
	}
	d.cleanUp = &done
}
