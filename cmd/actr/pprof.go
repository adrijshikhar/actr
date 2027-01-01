package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/pprof"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/telemetry"
)

const (
	defaultMaxTelemetryRows = 250_000
	defaultMaxTelemetryDays = 30
)

func applyTelemetryRetention(srv *monitor.Server, ret config.RetentionYAMLConfig) {
	if srv == nil {
		return
	}
	maxRows := defaultMaxTelemetryRows
	if ret.MaxTelemetryRows > 0 {
		maxRows = ret.MaxTelemetryRows
	}
	maxDays := defaultMaxTelemetryDays
	if ret.MaxTelemetryDays > 0 {
		maxDays = ret.MaxTelemetryDays
	}
	srv.WithTelemetryRetention(maxRows, time.Duration(maxDays)*24*time.Hour)
}

// startIdleHostTelemetry periodically samples and publishes host-level telemetry
// (CPU, memory, disk/net I/O, thermal, battery, frequency, throttling) until ctx is cancelled.
func startIdleHostTelemetry(ctx context.Context, srv *monitor.Server, otelMgr *telemetry.Manager, interval time.Duration, workspaceDir string) {
	if srv == nil || interval <= 0 {
		return
	}
	sampler := monitor.NewTelemetrySampler()
	if workspaceDir != "" {
		sampler.SetWorkspaceDir(workspaceDir)
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		defer sampler.Close()

		// Prime delta baseline and record an initial sample.
		if s := sampler.Sample(); s != nil {
			srv.Publish(monitor.Event{Type: monitor.EventTelemetry, Telemetry: s})
			if otelMgr != nil {
				otelMgr.RecordTelemetrySample(ctx, "", "", s)
			}
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if s := sampler.Sample(); s != nil {
					srv.Publish(monitor.Event{Type: monitor.EventTelemetry, Telemetry: s})
					if otelMgr != nil {
						otelMgr.RecordTelemetrySample(ctx, "", "", s)
					}
				}
			}
		}
	}()
}

func isLoopbackHost(host string) bool {
	trimmed := strings.Trim(strings.TrimSpace(host), "[]")
	if trimmed == "" || trimmed == "localhost" {
		return true
	}
	ip := net.ParseIP(trimmed)
	return ip != nil && ip.IsLoopback()
}

// startPprofServer launches an isolated net/http/pprof server on addr (never touching
// http.DefaultServeMux) and shuts it down gracefully when ctx is cancelled.
func startPprofServer(ctx context.Context, addr string) (string, func(), error) {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return "", nil, fmt.Errorf("listen pprof on %s: %w", addr, err)
	}

	host, _, splitErr := net.SplitHostPort(l.Addr().String())
	if splitErr == nil && !isLoopbackHost(host) {
		logger.Warn("pprof server is bound to a non-loopback address; restrict access with SSH tunnel or firewall", "addr", l.Addr().String())
	} else {
		logger.Info("pprof profiling server listening", "addr", l.Addr().String())
	}

	srv := &http.Server{
		Addr:              l.Addr().String(),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Warn("pprof server stopped with error", "error", err)
		}
	}()

	var stopOnce sync.Once
	var stopAfter atomic.Pointer[func() bool]
	stop := func() {
		stopOnce.Do(func() {
			if fn := stopAfter.Load(); fn != nil && *fn != nil {
				(*fn)()
			}
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutdownCtx)
		})
	}
	afterFn := context.AfterFunc(ctx, stop)
	stopAfter.Store(&afterFn)

	return l.Addr().String(), stop, nil
}
