import { useEffect, useState, useCallback, useRef, useMemo } from 'react';
import {
  ArrowLeft,
  Terminal,
  Activity,
  CheckCircle2,
  XCircle,
  Clock,
  RotateCcw,
  Layers,
  AlertTriangle,
} from 'lucide-react';
import {
  fetchRun,
  fetchLogs,
  fetchRunMetrics,
  fetchCurrentMetrics,
  ApiError,
  type RunRecord,
  type StepMetadata,
  type TelemetrySample,
} from '@/lib/api';
import { subscribeLogs, type SSELogEvent } from '@/lib/sse';
import type { RunDetailTab } from '@/lib/router';
import { LogViewer } from '@/components/LogViewer';
import { VitalsAreaChart, ThroughputChart } from '@/components/charts';
import { RunStatusBadge } from '@/components/runs/RunStatusBadge';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { Tabs, TabsList, TabsTrigger, TabsContent } from '@/components/ui/tabs';
import { StateBanner } from '@/components/ui/StateBanner';
import { EmptyState } from '@/components/ui/EmptyState';
import { SkeletonCard } from '@/components/ui/Skeleton';
import { cn, formatBytes, formatDuration, formatRelativeTime } from '@/lib/utils';

export interface RunDetailViewProps {
  runId: string | null;
  initialTab?: RunDetailTab;
  onTabChange?: (tab: RunDetailTab) => void;
  onBack: () => void;
  onAuthRequired?: () => void;
}

interface StoredLogLine {
  line: string;
  stepId?: string;
}

const DEFAULT_LOG_LIMIT = 5000;
const MAX_LOG_LIMIT = 20000;
const MAX_STEP_CACHE_ENTRIES = 20;

function isLiveStatus(status?: string): boolean {
  return status === 'running' || status === 'in_progress' || status === 'pending';
}

function isTerminalStatus(status?: string): boolean {
  return (
    status === 'completed' ||
    status === 'success' ||
    status === 'failed' ||
    status === 'failure' ||
    status === 'cancelled' ||
    status === 'canceled' ||
    status === 'skipped' ||
    status === 'interrupted'
  );
}

export function RunDetailView({
  runId,
  initialTab = 'logs',
  onTabChange,
  onBack,
  onAuthRequired,
}: RunDetailViewProps) {
  const [run, setRun] = useState<RunRecord | null>(null);
  const [steps, setSteps] = useState<StepMetadata[]>([]);
  const [selectedStepId, setSelectedStepId] = useState<string | null>(null);
  const [logLines, setLogLines] = useState<StoredLogLine[]>([]);
  const [logsTruncated, setLogsTruncated] = useState(false);
  const [logLimit, setLogLimit] = useState(DEFAULT_LOG_LIMIT);
  const [loadingMoreLogs, setLoadingMoreLogs] = useState(false);
  const [stepLogs, setStepLogs] = useState<string[] | null>(null);
  const [metrics, setMetrics] = useState<TelemetrySample[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notFound, setNotFound] = useState(false);
  const [activeTab, setActiveTab] = useState<RunDetailTab>(initialTab);

  const unsubscribeRef = useRef<(() => void) | null>(null);
  const stepLogsCacheRef = useRef<Map<string, string[]>>(new Map());
  const selectedStepIdRef = useRef<string | null>(selectedStepId);
  const logLimitRef = useRef(DEFAULT_LOG_LIMIT);
  const loadSeqRef = useRef(0);
  const loadRunAbortRef = useRef<AbortController | null>(null);
  const loadRunDataRef = useRef<() => Promise<void>>(async () => {});
  const completionRefreshTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const prevRunStatusRef = useRef<{ runId: string | null; status?: string }>({ runId: null });
  const onAuthRequiredRef = useRef(onAuthRequired);
  onAuthRequiredRef.current = onAuthRequired;

  useEffect(() => {
    setActiveTab(initialTab);
  }, [initialTab]);

  useEffect(() => {
    selectedStepIdRef.current = selectedStepId;
  }, [selectedStepId]);

  useEffect(() => {
    logLimitRef.current = logLimit;
  }, [logLimit]);

  // Reset per-run view state when navigating to a different run
  useEffect(() => {
    if (completionRefreshTimerRef.current !== null) {
      clearTimeout(completionRefreshTimerRef.current);
      completionRefreshTimerRef.current = null;
    }
    loadRunAbortRef.current?.abort();
    prevRunStatusRef.current = { runId, status: undefined };
    logLimitRef.current = DEFAULT_LOG_LIMIT;
    setRun(null);
    setSteps([]);
    setSelectedStepId(null);
    setLogLines([]);
    setLogsTruncated(false);
    setLogLimit(DEFAULT_LOG_LIMIT);
    setLoadingMoreLogs(false);
    setStepLogs(null);
    setMetrics([]);
    setError(null);
    setNotFound(false);
    setLoading(Boolean(runId));
  }, [runId]);

  // Cancel timers and in-flight requests on unmount
  useEffect(() => {
    return () => {
      if (completionRefreshTimerRef.current !== null) {
        clearTimeout(completionRefreshTimerRef.current);
        completionRefreshTimerRef.current = null;
      }
      loadRunAbortRef.current?.abort();
    };
  }, []);

  const loadRunData = useCallback(async () => {
    if (!runId) return;
    loadRunAbortRef.current?.abort();
    const controller = new AbortController();
    loadRunAbortRef.current = controller;
    const seq = ++loadSeqRef.current;

    try {
      setLoading(true);
      setError(null);
      setNotFound(false);

      const runData = await fetchRun(runId, controller.signal);
      if (controller.signal.aborted || seq !== loadSeqRef.current) return;
      setRun(runData);
      if (runData.steps && runData.steps.length > 0) {
        setSteps(runData.steps);
      }

      // Load metrics
      try {
        const m = await fetchRunMetrics(runId, controller.signal);
        if (controller.signal.aborted || seq !== loadSeqRef.current) return;
        if (m && m.length > 0) {
          setMetrics(m);
        } else if (isLiveStatus(runData.status)) {
          const cur = await fetchCurrentMetrics(controller.signal);
          if (controller.signal.aborted || seq !== loadSeqRef.current) return;
          if (cur) {
            setMetrics([cur]);
          }
        }
      } catch (e: unknown) {
        if (e instanceof ApiError && e.status === 401) {
          onAuthRequiredRef.current?.();
          return;
        }
      }

      // Fetch initial bounded tail of logs
      try {
        const res = await fetchLogs(
          runId,
          undefined,
          {
            tail: true,
            maxLines: logLimitRef.current,
          },
          controller.signal
        );
        if (controller.signal.aborted || seq !== loadSeqRef.current) return;
        setLogLines((res.logs || []).map((l) => ({ line: l })));
        setLogsTruncated(Boolean(res.truncated));
      } catch (e: unknown) {
        if (e instanceof ApiError && e.status === 401) {
          onAuthRequiredRef.current?.();
          return;
        }
      }
    } catch (err: unknown) {
      if (controller.signal.aborted || seq !== loadSeqRef.current) return;
      if (err instanceof ApiError) {
        if (err.status === 401) {
          onAuthRequiredRef.current?.();
          return;
        }
        if (err.status === 404) {
          setNotFound(true);
          return;
        }
      }
      setError(err instanceof Error ? err.message : 'Failed to load run details');
    } finally {
      if (!controller.signal.aborted && seq === loadSeqRef.current) {
        setLoading(false);
      }
    }
  }, [runId]);

  useEffect(() => {
    loadRunDataRef.current = loadRunData;
  }, [loadRunData]);

  useEffect(() => {
    loadRunData();
  }, [loadRunData]);

  // Step log loading with bounded LRU cache (max 20 entries)
  useEffect(() => {
    if (!runId || !selectedStepId) {
      setStepLogs(null);
      return;
    }

    const isFinished = isTerminalStatus(run?.status);
    const cacheKey = `${runId}:${selectedStepId}`;
    const cache = stepLogsCacheRef.current;

    if (isFinished && cache.has(cacheKey)) {
      const cached = cache.get(cacheKey)!;
      // Refresh LRU recency
      cache.delete(cacheKey);
      cache.set(cacheKey, cached);
      setStepLogs(cached);
      return;
    }

    const controller = new AbortController();
    fetchLogs(runId, selectedStepId, undefined, controller.signal)
      .then((res) => {
        if (controller.signal.aborted) return;
        const fetched = res.logs || [];
        if (isFinished) {
          if (cache.has(cacheKey)) {
            cache.delete(cacheKey);
          } else if (cache.size >= MAX_STEP_CACHE_ENTRIES) {
            const oldestKey = cache.keys().next().value;
            if (oldestKey !== undefined) {
              cache.delete(oldestKey);
            }
          }
          cache.set(cacheKey, fetched);
        }
        setStepLogs(fetched);
      })
      .catch((err: unknown) => {
        if (controller.signal.aborted) return;
        if (err instanceof ApiError && err.status === 401) {
          onAuthRequiredRef.current?.();
        }
      });

    return () => controller.abort();
  }, [runId, selectedStepId, run?.status]);

  const handleLoadMoreLogs = useCallback(async () => {
    if (!runId || loadingMoreLogs || logLimit >= MAX_LOG_LIMIT) return;
    const seq = loadSeqRef.current;
    try {
      setLoadingMoreLogs(true);
      const res = await fetchLogs(runId, undefined, {
        tail: true,
        maxLines: MAX_LOG_LIMIT,
      });
      if (seq !== loadSeqRef.current) return;
      logLimitRef.current = MAX_LOG_LIMIT;
      setLogLimit(MAX_LOG_LIMIT);
      setLogLines((res.logs || []).map((l) => ({ line: l })));
      setLogsTruncated(Boolean(res.truncated));
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
      }
    } finally {
      if (seq === loadSeqRef.current) {
        setLoadingMoreLogs(false);
      }
    }
  }, [runId, loadingMoreLogs, logLimit]);

  const runStatus = run?.status;

  // Split completion-refresh timer effect so transitioning live -> terminal doesn't cancel its own timer
  useEffect(() => {
    const prev = prevRunStatusRef.current;
    const transitionedToTerminal =
      Boolean(runId) &&
      prev.runId === runId &&
      isLiveStatus(prev.status) &&
      isTerminalStatus(runStatus);

    prevRunStatusRef.current = { runId, status: runStatus };

    if (transitionedToTerminal) {
      if (completionRefreshTimerRef.current !== null) {
        clearTimeout(completionRefreshTimerRef.current);
      }
      completionRefreshTimerRef.current = setTimeout(() => {
        completionRefreshTimerRef.current = null;
        loadRunDataRef.current();
      }, 600);
    }
  }, [runId, runStatus]);

  // SSE live log + metrics subscription when run is live
  useEffect(() => {
    if (!runId || !runStatus || !isLiveStatus(runStatus)) return;

    let active = true;
    let polling = false;

    const unsub = subscribeLogs(runId, (evt: SSELogEvent) => {
      if (!active) return;
      const text = evt.log_line || evt.line;
      if (text) {
        setLogLines((prev) => {
          const next = [...prev, { line: text, stepId: evt.step_id }];
          if (next.length > MAX_LOG_LIMIT) {
            setLogsTruncated(true);
            return next.slice(next.length - MAX_LOG_LIMIT);
          }
          return next;
        });

        if (evt.step_id && evt.step_id === selectedStepIdRef.current) {
          setStepLogs((prev) => {
            const next = prev !== null ? [...prev, text] : [text];
            return next.length > MAX_LOG_LIMIT
              ? next.slice(next.length - MAX_LOG_LIMIT)
              : next;
          });
        }

        if (evt.step_id && !evt.step) {
          setSteps((prev) => {
            const idx = prev.findIndex((s) => s.id === evt.step_id);
            if (idx < 0) return prev;
            const st = prev[idx].status;
            if (
              st === 'running' ||
              st === 'in_progress' ||
              isTerminalStatus(st)
            ) {
              return prev;
            }
            const updated = [...prev];
            updated[idx] = { ...updated[idx], status: 'running' };
            return updated;
          });
        }
      }

      if (evt.step) {
        setSteps((prev) => {
          const incoming = evt.step as StepMetadata;
          const idx = prev.findIndex(
            (s) => s.id === incoming.id || s.name === incoming.name
          );
          if (idx >= 0) {
            const updated = [...prev];
            updated[idx] = { ...updated[idx], ...incoming };
            return updated;
          }
          return [...prev, incoming];
        });
      }

      if (evt.job || evt.type === 'job_complete' || evt.type === 'run_finished') {
        setRun((prev) =>
          prev ? { ...prev, status: evt.job?.status || 'completed' } : prev
        );
      }
    });

    unsubscribeRef.current = unsub;

    const metricsInterval = window.setInterval(async () => {
      if (!active || polling) return;
      polling = true;
      try {
        const m = await fetchRunMetrics(runId);
        if (!active) return;
        if (m && m.length > 0) {
          setMetrics(m);
        } else {
          const cur = await fetchCurrentMetrics();
          if (!active) return;
          if (cur) {
            setMetrics((prev) => [...prev, cur].slice(-30));
          }
        }
      } catch {
        // Ignore transient polling errors
      } finally {
        polling = false;
      }
    }, 2500);

    return () => {
      active = false;
      unsub();
      if (unsubscribeRef.current === unsub) {
        unsubscribeRef.current = null;
      }
      window.clearInterval(metricsInterval);
    };
  }, [runId, runStatus]);

  const livePeakCPU = useMemo(() => {
    let peak = run?.metrics_summary?.peak_cpu_percent || 0;
    if (metrics.length > 0) {
      const maxSample = Math.max(
        ...metrics.map((m) => Math.max(m.step_cpu || 0, m.host_cpu || 0))
      );
      if (maxSample > peak) peak = maxSample;
    }
    return peak;
  }, [metrics, run?.metrics_summary]);

  const livePeakRSS = useMemo(() => {
    let peak = run?.metrics_summary?.peak_rss_bytes || 0;
    if (metrics.length > 0) {
      const maxSample = Math.max(
        ...metrics.map((m) => Math.max(m.step_rss_bytes || 0, m.host_mem_used || 0))
      );
      if (maxSample > peak) peak = maxSample;
    }
    return peak;
  }, [metrics, run?.metrics_summary]);

  const liveDiskWritten = useMemo(() => {
    if (run?.metrics_summary?.total_disk_written_bytes) {
      return run.metrics_summary.total_disk_written_bytes;
    }
    if (metrics.length > 0) {
      const latest = metrics[metrics.length - 1];
      if (latest.disk_written_bytes) return latest.disk_written_bytes;
      return latest.disk_write_rate || 0;
    }
    return 0;
  }, [metrics, run?.metrics_summary]);

  const liveNetworkIO = useMemo(() => {
    if (run?.metrics_summary) {
      const total =
        (run.metrics_summary.total_net_rx_bytes || 0) +
        (run.metrics_summary.total_net_tx_bytes || 0);
      if (total > 0) return total;
    }
    if (metrics.length > 0) {
      const latest = metrics[metrics.length - 1];
      if (latest.net_rx_bytes || latest.net_tx_bytes) {
        return (latest.net_rx_bytes || 0) + (latest.net_tx_bytes || 0);
      }
      return (latest.net_rx_rate || 0) + (latest.net_tx_rate || 0);
    }
    return 0;
  }, [metrics, run?.metrics_summary]);

  const displayedLogs = useMemo(() => {
    if (!selectedStepId) {
      return logLines.map((l) => l.line);
    }
    if (stepLogs !== null) {
      return stepLogs;
    }
    const filtered = logLines.filter((l) => !l.stepId || l.stepId === selectedStepId);
    return filtered.map((l) => l.line);
  }, [logLines, selectedStepId, stepLogs]);

  if (!runId) {
    return (
      <EmptyState
        icon={Terminal}
        title="No Run Selected"
        description="Select a workflow run from History or Overview to inspect execution logs and telemetry."
        actionLabel="Back to History"
        onAction={onBack}
      />
    );
  }

  if (notFound) {
    return (
      <EmptyState
        icon={AlertTriangle}
        title={`Run "${runId.slice(0, 12)}" Not Found`}
        description="This run record does not exist or has been pruned from history."
        actionLabel="Back to History"
        onAction={onBack}
        secondaryAction={
          <Button type="button" variant="ghost" size="sm" onClick={loadRunData}>
            <RotateCcw className="w-3.5 h-3.5" />
            Retry
          </Button>
        }
      />
    );
  }

  if (loading && !run) {
    return (
      <div className="space-y-4">
        <SkeletonCard />
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          <SkeletonCard className="lg:col-span-4 min-h-[360px]" />
          <SkeletonCard className="lg:col-span-8 min-h-[360px]" />
        </div>
      </div>
    );
  }

  if (error && !run) {
    return (
      <div className="space-y-4">
        <Button type="button" variant="outline" size="sm" onClick={onBack}>
          <ArrowLeft className="w-3.5 h-3.5" />
          Back to History
        </Button>
        <StateBanner
          variant="error"
          title="Unable to load run details"
          message={error}
          onRetry={loadRunData}
        />
      </div>
    );
  }

  const isRunning = isLiveStatus(run?.status);

  return (
    <div className="space-y-5">
      {error && (
        <StateBanner
          variant="error"
          title="Refresh failed"
          message={error}
          onRetry={loadRunData}
        />
      )}

      {/* Run Header Card */}
      <div className="rounded-geist bg-surface-1 border border-border card-pad space-y-3">
        <div className="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-3">
          <div className="flex items-center gap-3 min-w-0">
            <Button type="button" variant="outline" size="sm" onClick={onBack}>
              <ArrowLeft className="w-3.5 h-3.5" />
              <span>Back</span>
            </Button>

            <div className="flex items-center gap-2 min-w-0">
              <span className="font-mono text-[14px] font-semibold text-foreground tracking-tight truncate">
                {run?.workflow || run?.name || runId.slice(0, 8)}
              </span>
              <span className="font-mono text-[12px] text-muted-foreground tabular-nums flex-shrink-0">
                #{runId.slice(0, 8)}
              </span>
            </div>
          </div>

          <div className="flex items-center gap-2 flex-shrink-0">
            {run ? (
              <RunStatusBadge status={run.status} />
            ) : (
              <Badge variant="neutral">Unavailable</Badge>
            )}

            <Button
              type="button"
              variant="ghost"
              size="icon"
              onClick={loadRunData}
              disabled={loading}
              title="Refresh run"
              aria-label="Refresh run"
            >
              <RotateCcw className={cn('w-3.5 h-3.5', loading && 'animate-spin')} />
            </Button>
          </div>
        </div>

        {/* Metadata Details Row */}
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 pt-3 border-t border-border text-[12px] font-mono tabular-nums">
          <div>
            <div className="text-[10px] font-sans uppercase tracking-wider text-muted-foreground">
              Repository
            </div>
            <div className="text-foreground font-medium truncate mt-0.5">
              {run?.repo_alias || run?.repo || '—'}
            </div>
          </div>

          <div>
            <div className="text-[10px] font-sans uppercase tracking-wider text-muted-foreground">
              Driver
            </div>
            <div className="text-foreground font-medium truncate mt-0.5">
              {run?.driver || 'docker'}
            </div>
          </div>

          <div>
            <div className="text-[10px] font-sans uppercase tracking-wider text-muted-foreground">
              Duration
            </div>
            <div className="text-foreground font-medium truncate mt-0.5">
              {formatDuration(run?.duration_sec || 0)}
            </div>
          </div>

          <div>
            <div className="text-[10px] font-sans uppercase tracking-wider text-muted-foreground">
              Started
            </div>
            <div className="text-foreground font-medium truncate mt-0.5">
              {formatRelativeTime(run?.started_at || '')}
            </div>
          </div>
        </div>
      </div>

      {/* Split Layout: Left Pane Steps | Right Pane Tabs (Logs & Telemetry) */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 lg:h-[calc(100vh-290px)] min-h-[420px]">
        {/* Left Pane: Step Hierarchy */}
        <div className="lg:col-span-4 rounded-geist bg-surface-1 border border-border p-3 flex flex-col justify-between min-h-0 overflow-hidden">
          <div className="flex flex-col flex-1 min-h-0">
            <div className="flex items-center justify-between pb-2.5 mb-2 border-b border-border">
              <div className="flex items-center gap-2">
                <Layers className="w-4 h-4 text-accent-foreground" />
                <span className="text-[12px] font-semibold text-foreground">
                  Execution Steps
                </span>
              </div>
              <Badge variant="neutral" className="font-mono tabular-nums text-[11px]">
                {steps.length} steps
              </Badge>
            </div>

            <button
              type="button"
              onClick={() => setSelectedStepId(null)}
              className={cn(
                'w-full flex items-center justify-between px-3 py-2 rounded-geist text-[12px] font-mono transition-colors duration-100 mb-1 cursor-pointer text-left border',
                selectedStepId === null
                  ? 'bg-selection text-accent-foreground border-accent-foreground/25'
                  : 'text-foreground-secondary hover:text-foreground hover:bg-surface-2 border-transparent'
              )}
            >
              <div className="flex items-center gap-2">
                <Terminal className="w-3.5 h-3.5" />
                <span>All Steps (Full Stream)</span>
              </div>
              <span className="text-[11px] tabular-nums text-muted-foreground">
                {logLines.length} lines
              </span>
            </button>

            <div className="space-y-1 flex-1 min-h-0 overflow-y-auto pr-1">
              {steps.length === 0 ? (
                <div className="p-6 text-center text-muted-foreground text-[12px] space-y-1">
                  <p>No step metadata reported yet.</p>
                  <p className="text-[11px]">Steps appear as execution advances.</p>
                </div>
              ) : (
                steps.map((step, idx) => {
                  const stepFinished =
                    step.status === 'completed' || step.status === 'success';
                  const stepFailed = step.status === 'failed' || step.exit_code !== 0;
                  const stepActive =
                    step.status === 'running' || step.status === 'in_progress';
                  const isSelected = selectedStepId === step.id;

                  return (
                    <button
                      type="button"
                      key={step.id || idx}
                      onClick={() => setSelectedStepId(step.id)}
                      className={cn(
                        'w-full flex items-center justify-between p-2.5 rounded-geist text-[12px] font-mono transition-colors duration-100 cursor-pointer text-left border',
                        isSelected
                          ? 'bg-selection text-accent-foreground border-accent-foreground/25'
                          : 'bg-transparent text-foreground-secondary hover:text-foreground hover:bg-surface-2 border-transparent'
                      )}
                    >
                      <div className="flex items-center gap-2.5 min-w-0 pr-2">
                        {stepFinished ? (
                          <CheckCircle2 className="w-3.5 h-3.5 text-status-ok flex-shrink-0" />
                        ) : stepFailed ? (
                          <XCircle className="w-3.5 h-3.5 text-status-err flex-shrink-0" />
                        ) : stepActive ? (
                          <Activity className="w-3.5 h-3.5 text-accent-foreground animate-pulse flex-shrink-0" />
                        ) : (
                          <Clock className="w-3.5 h-3.5 text-muted-foreground flex-shrink-0" />
                        )}

                        <div className="min-w-0 truncate">
                          <div className="font-medium text-foreground truncate text-[12px]">
                            {step.name || `Step ${step.number || idx + 1}`}
                          </div>
                          {step.oom_killed && (
                            <span className="text-[10px] text-status-err flex items-center gap-1">
                              <AlertTriangle className="w-3 h-3" />
                              OOM Killed
                            </span>
                          )}
                        </div>
                      </div>

                      <div className="text-right flex-shrink-0 text-[11px] tabular-nums text-muted-foreground">
                        {step.duration_sec ? `${step.duration_sec.toFixed(1)}s` : '—'}
                      </div>
                    </button>
                  );
                })
              )}
            </div>
          </div>

          <div className="pt-2 border-t border-border text-[11px] font-mono tabular-nums text-muted-foreground flex items-center justify-between">
            <span>Filter: {selectedStepId ? 'Active Step' : 'All Output'}</span>
            <span>{displayedLogs.length} lines</span>
          </div>
        </div>

        {/* Right Pane: Tabs for Logs and Metrics */}
        <div className="lg:col-span-8 flex flex-col min-w-0">
          <Tabs
            value={activeTab}
            onValueChange={(v) => {
              const nextTab = v === 'metrics' ? 'metrics' : 'logs';
              setActiveTab(nextTab);
              onTabChange?.(nextTab);
            }}
            className="flex-1 flex flex-col"
          >
            <div className="flex items-center justify-between mb-3 select-none">
              <TabsList>
                <TabsTrigger value="logs" className="gap-1.5 font-mono text-[12px]">
                  <Terminal className="w-3.5 h-3.5" />
                  <span>Console Logs</span>
                </TabsTrigger>
                <TabsTrigger value="metrics" className="gap-1.5 font-mono text-[12px]">
                  <Activity className="w-3.5 h-3.5 text-accent-foreground" />
                  <span>Telemetry Metrics</span>
                  {metrics.length > 0 && (
                    <span className="ml-1 text-[10px] px-1.5 py-0 rounded bg-surface-2 text-foreground-secondary tabular-nums">
                      {metrics.length}
                    </span>
                  )}
                </TabsTrigger>
              </TabsList>
            </div>

            {/* Logs Tab */}
            <TabsContent value="logs" className="flex-1 mt-0">
              {!selectedStepId && logsTruncated && (
                <StateBanner
                  variant="warn"
                  message={`Showing last ${logLines.length.toLocaleString()} log lines — earlier lines were truncated.`}
                  className="mb-2.5"
                  actions={
                    logLimit < MAX_LOG_LIMIT ? (
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={handleLoadMoreLogs}
                        disabled={loadingMoreLogs}
                      >
                        {loadingMoreLogs
                          ? 'Loading…'
                          : `Load up to ${MAX_LOG_LIMIT.toLocaleString()} lines`}
                      </Button>
                    ) : (
                      <span className="text-[11px] font-mono text-status-warn">
                        Max limit ({MAX_LOG_LIMIT.toLocaleString()}) reached
                      </span>
                    )
                  }
                />
              )}
              <LogViewer
                logs={displayedLogs}
                isLoading={loading}
                isStreaming={isRunning}
                height={520}
                title={
                  selectedStepId
                    ? `Step Output: ${steps.find((s) => s.id === selectedStepId)?.name || selectedStepId}`
                    : 'Workflow Execution Console'
                }
                emptyMessage="No output received for this step."
              />
            </TabsContent>

            {/* Telemetry Tab */}
            <TabsContent value="metrics" className="flex-1 mt-0 space-y-4">
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                <div className="p-3 rounded-geist bg-surface-1 border border-border">
                  <div className="text-[10px] font-mono text-muted-foreground uppercase">
                    Peak CPU
                  </div>
                  <div className="text-[18px] leading-6 font-bold font-mono tabular-nums text-foreground mt-0.5">
                    {livePeakCPU.toFixed(1)}%
                  </div>
                </div>

                <div className="p-3 rounded-geist bg-surface-1 border border-border">
                  <div className="text-[10px] font-mono text-muted-foreground uppercase">
                    Peak RSS
                  </div>
                  <div className="text-[18px] leading-6 font-bold font-mono tabular-nums text-foreground mt-0.5">
                    {formatBytes(livePeakRSS)}
                  </div>
                </div>

                <div className="p-3 rounded-geist bg-surface-1 border border-border">
                  <div className="text-[10px] font-mono text-muted-foreground uppercase">
                    Disk Written
                  </div>
                  <div className="text-[18px] leading-6 font-bold font-mono tabular-nums text-foreground mt-0.5">
                    {formatBytes(liveDiskWritten)}
                  </div>
                </div>

                <div className="p-3 rounded-geist bg-surface-1 border border-border">
                  <div className="text-[10px] font-mono text-muted-foreground uppercase">
                    Network I/O
                  </div>
                  <div className="text-[18px] leading-6 font-bold font-mono tabular-nums text-foreground mt-0.5">
                    {formatBytes(liveNetworkIO)}
                  </div>
                </div>
              </div>

              <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
                <VitalsAreaChart
                  data={metrics}
                  height={240}
                  title="Process & Host Vitals (CPU / Memory)"
                  description="Live sampled CPU percentage and memory resident set size (RSS)"
                />

                <ThroughputChart
                  data={metrics}
                  height={240}
                  title="I/O & Network Throughput"
                  description="Disk write throughput rate and network interface ingress/egress"
                />
              </div>
            </TabsContent>
          </Tabs>
        </div>
      </div>
    </div>
  );
}
