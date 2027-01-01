import * as React from 'react';
import { Server } from 'lucide-react';
import { Card, RunnerCard } from '@/components/ui/card';
import { EmptyState, SkeletonCard } from '@/components/ui/empty-state';
import type { RunnerInfo } from '@/lib/api';
import { calculateSlotSummary } from '@/lib/slots';
import { useOptionalAppContext } from './runners/useOptionalAppContext';

export interface RunnersViewProps {
  runners: RunnerInfo[];
  onRefresh: () => void;
  isLoading?: boolean;
}

function mapRunnerToCardProps(runner: RunnerInfo) {
  const usedSlots = Math.max(0, runner.active_slots ?? 0);
  const maxSlots = Math.max(0, runner.max_concurrency ?? 0);
  const freeSlots = Math.max(0, maxSlots - usedSlots);
  const isBusy = runner.status?.toLowerCase() === 'busy' || usedSlots > 0;
  return {
    name: runner.name || '—',
    repo: runner.repo || '—',
    usedSlots,
    maxSlots,
    freeSlots,
    status: (isBusy ? 'busy' : 'idle') as 'busy' | 'idle',
  };
}

function useRegisterRefresh(
  ref: React.MutableRefObject<(() => void | Promise<void>) | null> | undefined,
  onRefresh: () => void
) {
  React.useEffect(() => {
    if (!ref) return;
    const handler = () => onRefresh();
    ref.current = handler;
    return () => {
      if (ref.current === handler) ref.current = null;
    };
  }, [ref, onRefresh]);
}

function RunnersSkeletonGrid() {
  return (
    <div className="grid grid-cols-1 gap-3 md:grid-cols-2 md:gap-4 xl:grid-cols-3">
      {Array.from({ length: 3 }).map((_, idx) => (
        <SkeletonCard key={idx} className="min-h-[156px]" />
      ))}
    </div>
  );
}

/**
 * Displays configured runners and slot utilization.
 * Runner log panel is omitted because the /api/runner-events backend endpoint is not yet implemented.
 */
export function RunnersView({ runners = [], onRefresh, isLoading }: RunnersViewProps) {
  const ctx = useOptionalAppContext();
  const loading = isLoading ?? (ctx?.isLoading && runners.length === 0) ?? false;
  useRegisterRefresh(ctx?.refreshHandlerRef, onRefresh);

  if (loading && runners.length === 0) return <RunnersSkeletonGrid />;
  if (runners.length === 0) {
    return (
      <Card className="p-0">
        <EmptyState
          icon={<Server className="h-10 w-10 stroke-[1.5]" />}
          title="No runners configured"
          description="Configure runners in your actr config file and start the daemon to execute jobs."
        />
      </Card>
    );
  }

  const summary = calculateSlotSummary(runners, ctx?.status?.max_concurrent_jobs, ctx?.status?.active_jobs);
  return (
    <div className="space-y-4">
      <Card className="flex min-h-[46px] flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3">
        <span className="text-[13px] leading-[20px] font-medium text-actr-heading tabular-nums">
          {summary.usedSlots} of {summary.totalSlots} slots in use
        </span>
        <span className="text-[12px] leading-[16px] text-actr-muted-text tabular-nums">
          {summary.busyRunners} busy · {summary.idleRunners} idle
        </span>
      </Card>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2 md:gap-4 xl:grid-cols-3">
        {runners.map((runner, idx) => (
          <RunnerCard key={`${runner.name}-${runner.repo}-${idx}`} {...mapRunnerToCardProps(runner)} />
        ))}
      </div>
    </div>
  );
}
