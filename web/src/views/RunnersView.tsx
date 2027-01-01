import * as React from 'react';
import { Card, RunnerCard } from '@/components/ui/card';
import { EmptyState, SkeletonCard } from '@/components/ui/empty-state';
import type { RunnerInfo } from '@/lib/api';
import { calculateSlotSummary } from '@/lib/slots';
import { useIsPhone } from '@/context/useToastController';
import { resolveDaemonRunning } from './dashboard/dashboardUtils';
import { RunnerLogPanel } from './runners/RunnerLogPanel';
import { useOptionalAppContext } from './runners/useOptionalAppContext';

export interface RunnersViewProps {
  runners: RunnerInfo[];
  onRefresh: () => void | Promise<void>;
  isLoading?: boolean;
  isUnauthorized?: boolean;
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
  onRefresh: () => void | Promise<void>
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

export function RunnersView({
  runners = [],
  onRefresh,
  isLoading,
  isUnauthorized,
}: RunnersViewProps) {
  const ctx = useOptionalAppContext();
  const unauthorized = isUnauthorized ?? ctx?.isUnauthorized ?? false;
  const loading = isLoading ?? (ctx?.isLoading && runners.length === 0) ?? false;
  const phone = useIsPhone();
  const refreshLogRef = React.useRef<(() => void) | null>(null);
  const refresh = React.useCallback(() => {
    refreshLogRef.current?.();
    return onRefresh();
  }, [onRefresh]);
  useRegisterRefresh(ctx?.refreshHandlerRef, refresh);

  if (unauthorized) {
    return (
      <Card className="flex min-h-[230px] items-center justify-center p-6 text-[13px] leading-[20px] text-actr-muted-text">
        —
      </Card>
    );
  }
  const names = [...new Set(runners.map(({ name }) => name).filter((name) => name && name !== 'daemon'))];
  return (
    <div className="flex h-full flex-col gap-4">
      <RunnerCards runners={runners} loading={loading} context={ctx} />
      <RunnerLogPanel runners={names} daemonRunning={resolveDaemonRunning(ctx?.status ?? null, ctx?.serviceStatus ?? null)}
        timeMode={ctx?.logTimes ?? 'utc'} phone={phone} refreshRef={refreshLogRef} />
    </div>
  );
}

function RunnerCards({ runners, loading, context }: {
  runners: RunnerInfo[];
  loading: boolean;
  context: ReturnType<typeof useOptionalAppContext>;
}) {
  if (loading && runners.length === 0) return <RunnersSkeletonGrid />;
  if (runners.length === 0) {
    return (
      <Card className="shrink-0 p-0">
        <EmptyState
          title="No runners configured"
          description="Configure runners in your actr config file and start the daemon to execute jobs."
        />
      </Card>
    );
  }
  const summary = calculateSlotSummary(runners, context?.status?.max_concurrent_jobs, context?.status?.active_jobs);
  return (
    <>
      <Card className="flex min-h-[46px] shrink-0 flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3">
        <span className="text-[13px] leading-[20px] font-medium text-actr-heading tabular-nums">
          {summary.usedSlots} of {summary.totalSlots} slots in use
        </span>
        <span className="text-[12px] leading-[16px] text-actr-muted-text tabular-nums">
          {summary.busyRunners} busy · {summary.idleRunners} idle
        </span>
      </Card>
      <div className="grid shrink-0 grid-cols-1 gap-3 md:grid-cols-2 md:gap-4 xl:grid-cols-3">
        {runners.map((runner, idx) => (
          <RunnerCard key={`${runner.name}-${runner.repo}-${idx}`} {...mapRunnerToCardProps(runner)} />
        ))}
      </div>
    </>
  );
}
