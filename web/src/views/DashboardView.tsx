import { useState, useEffect, useCallback, useRef } from 'react';
import {
  Power,
  Server,
  Cpu,
  HardDrive,
  History,
  Activity,
  Clock,
  Boxes,
  RotateCcw,
} from 'lucide-react';
import {
  fetchRunners,
  fetchRuns,
  ApiError,
  type StatusResponse,
  type RunnerInfo,
  type RunRecord,
} from '@/lib/api';
import type { NavTab } from '@/lib/router';
import { SlotGauge } from '@/components/charts/SlotGauge';
import { RunsTable } from '@/components/runs/RunsTable';
import { Button } from '@/components/ui/button';
import { SkeletonCard } from '@/components/ui/Skeleton';
import { StateBanner } from '@/components/ui/StateBanner';
import { EmptyState } from '@/components/ui/EmptyState';
import {
  cn,
  formatBytes,
  formatDuration,
  formatAppVersion,
  getProgressWidthClass,
} from '@/lib/utils';

export interface DashboardViewProps {
  status: StatusResponse | null;
  onSelectRun: (id: string) => void;
  onNavigateTab: (tab: NavTab) => void;
  onStartService?: () => void;
  onRequestStopService?: () => void;
  serviceActionLoading?: boolean;
  onAuthRequired?: () => void;
}

const POLL_INTERVAL_MS = 5000;

export function DashboardView({
  status,
  onSelectRun,
  onNavigateTab,
  onStartService,
  onRequestStopService,
  serviceActionLoading = false,
  onAuthRequired,
}: DashboardViewProps) {
  const [runners, setRunners] = useState<RunnerInfo[]>([]);
  const [runs, setRuns] = useState<RunRecord[]>([]);
  const [totalRuns, setTotalRuns] = useState<number>(0);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const abortRef = useRef<AbortController | null>(null);
  const onAuthRequiredRef = useRef(onAuthRequired);
  onAuthRequiredRef.current = onAuthRequired;

  const loadOverview = useCallback(async (isInitial = false) => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    if (isInitial) setLoading(true);
    try {
      const [runnersData, runsRes] = await Promise.all([
        fetchRunners(controller.signal),
        fetchRuns({ limit: 10 }, controller.signal),
      ]);
      if (controller.signal.aborted) return;
      setRunners(runnersData || []);
      setRuns(runsRes.runs || []);
      setTotalRuns(runsRes.total ?? (runsRes.runs?.length || 0));
      setError(null);
    } catch (err: unknown) {
      if (controller.signal.aborted) return;
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
        return;
      }
      setError(err instanceof Error ? err.message : 'Failed to load dashboard overview');
    } finally {
      if (!controller.signal.aborted) {
        setLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    loadOverview(true);

    const interval = window.setInterval(() => {
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
        return;
      }
      loadOverview(false);
    }, POLL_INTERVAL_MS);

    const handleVisibility = () => {
      if (document.visibilityState === 'visible') {
        loadOverview(false);
      }
    };
    document.addEventListener('visibilitychange', handleVisibility);

    return () => {
      window.clearInterval(interval);
      document.removeEventListener('visibilitychange', handleVisibility);
      abortRef.current?.abort();
    };
  }, [loadOverview]);

  const totalActiveSlots = runners.reduce((acc, r) => acc + (r.active_slots || 0), 0);
  const totalMaxSlots =
    runners.reduce((acc, r) => acc + (r.max_concurrency || 0), 0) ||
    Math.max(status?.total_runners || 1, 1);
  const utilizationPct = Math.round((totalActiveSlots / Math.max(totalMaxSlots, 1)) * 100);

  const memUsed = status?.host_mem_used || 0;
  const memTotal = status?.host_mem_total || 1;
  const memPercent = Math.min(Math.round((memUsed / memTotal) * 100), 100);

  const activeRunsCount = Math.max(
    status?.active_jobs ?? 0,
    runs.filter((r) => r.status === 'running' || r.status === 'in_progress').length
  );
  const queuedRunsCount =
    status?.queued_jobs ?? runs.filter((r) => r.status === 'queued').length;
  const connected = Boolean(status?.daemon_connected);
  const versionDisplay = status?.version
    ? formatAppVersion(status.version).display
    : '—';

  return (
    <div className="space-y-6">
      {error && (
        <StateBanner
          variant="error"
          title="Unable to refresh overview"
          message={error}
          onRetry={() => loadOverview(true)}
        />
      )}

      {/* Top Vitals HUD Grid */}
      {loading && runs.length === 0 && runners.length === 0 ? (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
          <SkeletonCard className="min-h-[210px]" />
          <SkeletonCard className="min-h-[210px]" />
          <SkeletonCard className="min-h-[210px]" />
          <SkeletonCard className="min-h-[210px]" />
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
          {/* Cluster Capacity */}
          <div className="rounded-geist bg-surface-1 border border-border card-pad flex flex-col items-center justify-between min-h-[210px]">
            <div className="w-full flex items-center justify-between text-[12px] text-foreground-secondary pb-2 border-b border-border">
              <span className="font-semibold text-foreground">Cluster Capacity</span>
              <span className="font-mono text-[11px] tabular-nums text-muted-foreground">
                {runners.length} runner{runners.length === 1 ? '' : 's'}
              </span>
            </div>

            <div className="my-2">
              <SlotGauge
                activeSlots={totalActiveSlots}
                maxConcurrency={totalMaxSlots}
                label=""
                size={120}
                strokeWidth={9}
                showCard={false}
                sublabel={`${totalActiveSlots} of ${totalMaxSlots} slots occupied`}
              />
            </div>

            <div className="w-full flex items-center justify-between text-[11px] font-mono tabular-nums text-muted-foreground pt-2 border-t border-border">
              <span>Available: {Math.max(totalMaxSlots - totalActiveSlots, 0)}</span>
              <span>Utilization: {utilizationPct}%</span>
            </div>
          </div>

          {/* Daemon Service */}
          <div className="rounded-geist bg-surface-1 border border-border card-pad flex flex-col justify-between min-h-[210px]">
            <div>
              <div className="flex items-center justify-between text-[12px] text-foreground-secondary pb-2 border-b border-border">
                <span className="font-semibold text-foreground">Daemon Service</span>
                <Power className="w-3.5 h-3.5 text-muted-foreground" />
              </div>

              <div className="mt-4 space-y-2">
                <div className="flex items-center gap-2">
                  <span
                    className={cn(
                      'w-2.5 h-2.5 rounded-full flex-shrink-0',
                      connected ? 'bg-status-ok animate-pulse' : 'bg-status-err'
                    )}
                  />
                  <span className="text-[18px] leading-6 font-semibold tracking-tight text-foreground">
                    {connected ? 'Daemon Running' : 'Daemon Offline'}
                  </span>
                </div>
                <p className="text-[12px] text-foreground-secondary">
                  actr orchestrator {versionDisplay}
                </p>
                <p className="text-[11px] text-muted-foreground font-mono tabular-nums">
                  Uptime: {formatDuration(status?.uptime_seconds || 0)}
                </p>
              </div>
            </div>

            <div className="pt-3 border-t border-border flex items-center justify-between gap-2">
              {onStartService && onRequestStopService ? (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={connected ? onRequestStopService : onStartService}
                  disabled={serviceActionLoading || !status}
                  className="w-full justify-center"
                >
                  <Power className="w-3.5 h-3.5" />
                  <span>{connected ? 'Stop Daemon' : 'Start Daemon'}</span>
                </Button>
              ) : (
                <button
                  type="button"
                  onClick={() => onNavigateTab('vitals')}
                  className="text-[12px] font-mono text-accent-foreground hover:underline cursor-pointer"
                >
                  View Host Vitals →
                </button>
              )}
            </div>
          </div>

          {/* Host Node CPU */}
          <div className="rounded-geist bg-surface-1 border border-border card-pad flex flex-col justify-between min-h-[210px]">
            <div>
              <div className="flex items-center justify-between text-[12px] text-foreground-secondary pb-2 border-b border-border">
                <span className="font-semibold text-foreground">Host Node CPU</span>
                <Cpu className="w-3.5 h-3.5 text-muted-foreground" />
              </div>

              <div className="mt-4 space-y-1.5">
                <div className="text-[28px] leading-8 font-bold font-mono tabular-nums tracking-tight text-foreground">
                  {status?.host_cpu?.toFixed(1) ?? '0.0'}%
                </div>
                <p className="text-[12px] text-foreground-secondary">
                  Live aggregate utilization
                </p>
              </div>
            </div>

            <div className="space-y-2 pt-3 border-t border-border">
              <div className="w-full bg-surface-2 h-2 rounded-full overflow-hidden border border-border">
                <div
                  className={cn(
                    'bg-chart-cpu h-full transition-all duration-300 rounded-full',
                    getProgressWidthClass(status?.host_cpu || 0)
                  )}
                />
              </div>
              <div className="flex items-center justify-between text-[11px] font-mono tabular-nums text-muted-foreground">
                <span>Idle: {Math.max(100 - (status?.host_cpu || 0), 0).toFixed(1)}%</span>
                <button
                  type="button"
                  onClick={() => onNavigateTab('vitals')}
                  className="text-accent-foreground hover:underline cursor-pointer"
                >
                  Live Graph →
                </button>
              </div>
            </div>
          </div>

          {/* Host Memory */}
          <div className="rounded-geist bg-surface-1 border border-border card-pad flex flex-col justify-between min-h-[210px]">
            <div>
              <div className="flex items-center justify-between text-[12px] text-foreground-secondary pb-2 border-b border-border">
                <span className="font-semibold text-foreground">Host Memory</span>
                <HardDrive className="w-3.5 h-3.5 text-muted-foreground" />
              </div>

              <div className="mt-4 space-y-1.5">
                <div className="text-[24px] leading-7 font-bold font-mono tabular-nums tracking-tight text-foreground">
                  {formatBytes(memUsed)}
                </div>
                <p className="text-[12px] text-foreground-secondary tabular-nums">
                  of {formatBytes(memTotal)} allocated
                </p>
              </div>
            </div>

            <div className="space-y-2 pt-3 border-t border-border">
              <div className="w-full bg-surface-2 h-2 rounded-full overflow-hidden border border-border">
                <div
                  className={cn(
                    'bg-chart-mem h-full transition-all duration-300 rounded-full',
                    getProgressWidthClass(memPercent)
                  )}
                />
              </div>
              <div className="flex items-center justify-between text-[11px] font-mono tabular-nums text-muted-foreground">
                <span>{memPercent}% used</span>
                <button
                  type="button"
                  onClick={() => onNavigateTab('vitals')}
                  className="text-accent-foreground hover:underline cursor-pointer"
                >
                  Live Graph →
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Summary KPI Strip */}
      <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
        <div className="p-3 rounded-geist bg-surface-1 border border-border flex items-center justify-between">
          <div className="space-y-0.5">
            <div className="text-[11px] font-medium text-muted-foreground uppercase tracking-wider">
              Active Jobs
            </div>
            <div className="text-[20px] leading-6 font-bold font-mono tabular-nums text-foreground">
              {activeRunsCount}
            </div>
          </div>
          <Activity className="w-5 h-5 text-status-warn opacity-80" />
        </div>

        <div className="p-3 rounded-geist bg-surface-1 border border-border flex items-center justify-between">
          <div className="space-y-0.5">
            <div className="text-[11px] font-medium text-muted-foreground uppercase tracking-wider">
              Queued Tasks
            </div>
            <div
              className={cn(
                'text-[20px] leading-6 font-bold font-mono tabular-nums',
                queuedRunsCount > 0 ? 'text-status-warn' : 'text-foreground'
              )}
            >
              {queuedRunsCount}
            </div>
          </div>
          <Clock
            className={cn(
              'w-5 h-5 opacity-80',
              queuedRunsCount > 0 ? 'text-status-warn' : 'text-muted-foreground'
            )}
          />
        </div>

        <div className="p-3 rounded-geist bg-surface-1 border border-border flex items-center justify-between">
          <div className="space-y-0.5">
            <div className="text-[11px] font-medium text-muted-foreground uppercase tracking-wider">
              Total Runners
            </div>
            <div className="text-[20px] leading-6 font-bold font-mono tabular-nums text-foreground">
              {runners.length || status?.total_runners || 0}
            </div>
          </div>
          <Server className="w-5 h-5 text-accent-foreground opacity-80" />
        </div>

        <div className="p-3 rounded-geist bg-surface-1 border border-border flex items-center justify-between">
          <div className="space-y-0.5">
            <div className="text-[11px] font-medium text-muted-foreground uppercase tracking-wider">
              Total Runs
            </div>
            <div className="text-[20px] leading-6 font-bold font-mono tabular-nums text-foreground">
              {totalRuns}
            </div>
          </div>
          <History className="w-5 h-5 text-muted-foreground opacity-80" />
        </div>

        <div className="p-3 rounded-geist bg-surface-1 border border-border flex items-center justify-between col-span-2 sm:col-span-1">
          <div className="space-y-0.5">
            <div className="text-[11px] font-medium text-muted-foreground uppercase tracking-wider">
              Available Slots
            </div>
            <div className="text-[20px] leading-6 font-bold font-mono tabular-nums text-status-ok">
              {Math.max(totalMaxSlots - totalActiveSlots, 0)}
            </div>
          </div>
          <Boxes className="w-5 h-5 text-status-ok opacity-80" />
        </div>
      </div>

      {/* Active & Recent Workflow Runs */}
      <div className="space-y-2.5">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <History className="w-4 h-4 text-muted-foreground" />
            <h2 className="text-[13px] font-semibold text-foreground">
              Active & Recent Workflow Runs
            </h2>
          </div>

          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => onNavigateTab('history')}
            >
              View All
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => loadOverview(true)}
              disabled={loading}
            >
              <RotateCcw className={cn('w-3 h-3', loading && 'animate-spin')} />
              <span>Refresh</span>
            </Button>
          </div>
        </div>

        <RunsTable
          runs={runs}
          loading={loading}
          onSelectRun={onSelectRun}
          skeletonRows={5}
          emptyState={
            <EmptyState
              icon={Boxes}
              title="No workflow runs recorded"
              description="Trigger a workflow with actr run to stream execution logs and telemetry."
            />
          }
        />
      </div>
    </div>
  );
}
