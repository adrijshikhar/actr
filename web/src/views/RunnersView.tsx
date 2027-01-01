import { useState, useEffect, useCallback, useRef } from 'react';
import {
  Server,
  RotateCcw,
  Tag,
  GitBranch,
  Cpu,
  CheckCircle2,
  Clock,
  ArrowUpRight,
} from 'lucide-react';
import { fetchRunners, ApiError, type RunnerInfo } from '@/lib/api';
import { SlotGauge } from '@/components/charts/SlotGauge';
import { RunStatusBadge } from '@/components/runs/RunStatusBadge';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { SkeletonCard } from '@/components/ui/Skeleton';
import { StateBanner } from '@/components/ui/StateBanner';
import { EmptyState } from '@/components/ui/EmptyState';
import { cn } from '@/lib/utils';

export interface RunnersViewProps {
  onNavigateHistory: (repo: string) => void;
  onAuthRequired?: () => void;
}

const POLL_INTERVAL_MS = 10000;

export function RunnersView({
  onNavigateHistory,
  onAuthRequired,
}: RunnersViewProps) {
  const [runners, setRunners] = useState<RunnerInfo[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const abortRef = useRef<AbortController | null>(null);
  const onAuthRequiredRef = useRef(onAuthRequired);
  onAuthRequiredRef.current = onAuthRequired;

  const loadRunners = useCallback(async (isInitial = false) => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    if (isInitial) setLoading(true);
    try {
      const data = await fetchRunners(controller.signal);
      if (controller.signal.aborted) return;
      setRunners(data || []);
      setError(null);
    } catch (err: unknown) {
      if (controller.signal.aborted) return;
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
        return;
      }
      setError(err instanceof Error ? err.message : 'Failed to load runners');
    } finally {
      if (!controller.signal.aborted) {
        setLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    loadRunners(true);

    const interval = window.setInterval(() => {
      if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
        return;
      }
      loadRunners(false);
    }, POLL_INTERVAL_MS);

    const handleVisibility = () => {
      if (document.visibilityState === 'visible') {
        loadRunners(false);
      }
    };
    document.addEventListener('visibilitychange', handleVisibility);

    return () => {
      window.clearInterval(interval);
      document.removeEventListener('visibilitychange', handleVisibility);
      abortRef.current?.abort();
    };
  }, [loadRunners]);

  const totalSlots = runners.reduce((acc, r) => acc + (r.max_concurrency || 0), 0);
  const activeSlots = runners.reduce((acc, r) => acc + (r.active_slots || 0), 0);
  const totalQueued = runners.reduce((acc, r) => acc + (r.queued_jobs || 0), 0);

  return (
    <div className="space-y-6">
      {/* Top Header Card */}
      <div className="rounded-geist bg-surface-1 border border-border card-pad flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
        <div>
          <div className="flex items-center gap-2.5">
            <Server className="w-5 h-5 text-accent-foreground" />
            <h2 className="text-[16px] leading-[22px] font-semibold text-foreground tracking-tight">
              Registered Runners
            </h2>
            <Badge variant="neutral" className="font-mono tabular-nums text-[12px]">
              {runners.length}
            </Badge>
          </div>
          <p className="text-[12px] text-foreground-secondary mt-1">
            Active multi-tenant runners registered to execute CI/CD workflow steps across repositories.
          </p>
        </div>

        <div className="flex items-center gap-3">
          <div className="text-right hidden sm:block font-mono tabular-nums text-[12px] space-y-0.5">
            <div>
              <span className="text-muted-foreground">Slots: </span>
              <span className="text-foreground font-semibold">{activeSlots}</span>
              <span className="text-muted-foreground"> / {totalSlots}</span>
            </div>
            {totalQueued > 0 && (
              <div className="text-[11px] text-status-warn flex items-center justify-end gap-1">
                <Clock className="w-3 h-3" />
                <span>{totalQueued} waiting in queue</span>
              </div>
            )}
          </div>

          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => loadRunners(true)}
            disabled={loading}
          >
            <RotateCcw className={cn('w-3.5 h-3.5', loading && 'animate-spin')} />
            <span>Refresh</span>
          </Button>
        </div>
      </div>

      {error && (
        <StateBanner
          variant="error"
          title="Unable to load runners"
          message={error}
          onRetry={() => loadRunners(true)}
        />
      )}

      {/* Runners Grid */}
      {loading && runners.length === 0 ? (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          <SkeletonCard className="min-h-[260px]" />
          <SkeletonCard className="min-h-[260px]" />
          <SkeletonCard className="min-h-[260px]" />
        </div>
      ) : runners.length === 0 ? (
        <EmptyState
          icon={Server}
          title="No Runners Configured"
          description="Configure runners in your actr config or start the daemon with worker processes to execute workflow steps."
          actionLabel="Check Again"
          onAction={() => loadRunners(true)}
        />
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {runners.map((r, idx) => {
            const isBusy = r.status === 'busy' || (r.active_slots || 0) > 0;
            const availableSlots = Math.max(
              (r.max_concurrency || 1) - (r.active_slots || 0),
              0
            );

            return (
              <div
                key={`${r.name}-${r.repo}-${idx}`}
                className="rounded-geist bg-surface-1 border border-border card-pad flex flex-col justify-between hover:border-border-strong transition-colors space-y-4"
              >
                {/* Header */}
                <div className="flex items-start justify-between gap-2">
                  <div className="space-y-1 min-w-0">
                    <div className="font-mono font-semibold text-[14px] text-foreground truncate">
                      {r.name}
                    </div>
                    <div className="flex items-center gap-1.5 text-[12px] text-foreground-secondary truncate">
                      <GitBranch className="w-3.5 h-3.5 text-muted-foreground flex-shrink-0" />
                      <span className="truncate font-mono text-[11px]">{r.repo}</span>
                    </div>
                  </div>

                  <div className="flex items-center gap-1.5 flex-shrink-0">
                    {r.queued_jobs !== undefined && r.queued_jobs > 0 && (
                      <Badge variant="warn" className="font-mono tabular-nums text-[11px]">
                        <Clock className="w-3 h-3" />
                        <span>{r.queued_jobs} queued</span>
                      </Badge>
                    )}
                    <RunStatusBadge status={r.status || (isBusy ? 'busy' : 'online')} />
                  </div>
                </div>

                {/* Radial Concurrency SlotGauge */}
                <div className="py-1 flex justify-center">
                  <SlotGauge
                    activeSlots={r.active_slots || 0}
                    maxConcurrency={r.max_concurrency || 1}
                    size={110}
                    strokeWidth={8}
                    showCard={false}
                    label=""
                    sublabel={`${r.active_slots || 0} of ${r.max_concurrency || 1} slots`}
                  />
                </div>

                {/* Labels / Tags */}
                <div className="space-y-1.5">
                  <div className="text-[10px] font-mono uppercase tracking-wider text-muted-foreground flex items-center gap-1">
                    <Tag className="w-3 h-3" />
                    <span>Labels</span>
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {r.labels && r.labels.length > 0 ? (
                      r.labels.map((lbl, lIdx) => (
                        <Badge
                          key={lIdx}
                          variant="neutral"
                          className="font-mono text-[11px] px-1.5 py-0"
                        >
                          {lbl}
                        </Badge>
                      ))
                    ) : (
                      <span className="text-[11px] text-muted-foreground font-mono">
                        default, standard
                      </span>
                    )}
                  </div>
                </div>

                {/* Footer Slot Stats + History Link */}
                <div className="pt-3 border-t border-border flex items-center justify-between gap-2 text-[11px] font-mono tabular-nums text-foreground-secondary">
                  <div className="flex items-center gap-3">
                    <span className="inline-flex items-center gap-1">
                      <Cpu className="w-3 h-3 text-muted-foreground" />
                      Max: {r.max_concurrency}
                    </span>
                    {r.queued_jobs !== undefined && r.queued_jobs > 0 ? (
                      <span className="inline-flex items-center gap-1 text-status-warn">
                        <Clock className="w-3 h-3" />
                        {r.queued_jobs} queued
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1 text-status-ok">
                        <CheckCircle2 className="w-3 h-3" />
                        {availableSlots} free
                      </span>
                    )}
                  </div>

                  {r.repo && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => onNavigateHistory(r.repo)}
                      className="h-7 px-2 text-[11px] font-sans text-accent-foreground"
                    >
                      <span>Runs</span>
                      <ArrowUpRight className="w-3 h-3" />
                    </Button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
