import * as React from 'react';
import { ActionLink, Card, CardHead, RunnerCard, type RunnerCardProps } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/controls';
import { EmptyState } from '@/components/ui/empty-state';
import { RollingCount } from '@/components/ui/rolling-count';
import type { RunnerInfo } from '@/lib/api';
import type { LogTimeMode } from '@/lib/format';
import { calculateSlotSummary } from '@/lib/slots';
import { needsDate } from './logFormat';
import { EMPTY_RUNNER_FILTERS, fetchRunnerEvents, type RunnerEvent } from './runnerEventsApi';
import { phoneRunnerRow } from './runnerRows';
import { useOptionalAppContext } from './useOptionalAppContext';

function cardProps(runner: RunnerInfo, stopped: boolean): RunnerCardProps {
  const used = Math.max(0, runner.active_slots ?? 0);
  const max = Math.max(0, runner.max_concurrency ?? 0);
  const names = { name: runner.name || '--', repo: runner.repo || '--' };
  if (stopped) return { ...names, usedSlots: 0, maxSlots: 0, freeSlots: 0, status: 'offline' };
  const busy = runner.status?.toLowerCase() === 'busy' || used > 0;
  return { ...names, usedSlots: used, maxSlots: max, freeSlots: Math.max(0, max - used), status: busy ? 'busy' : 'idle' };
}

export function slotTexts(runners: RunnerInfo[], maxJobs?: number, activeJobs?: number) {
  const summary = calculateSlotSummary(runners, maxJobs, activeJobs);
  return {
    slots: <><RollingCount value={summary.usedSlots} /> of {summary.totalSlots} slots in use</>,
    runners: `${summary.busyRunners} busy · ${summary.idleRunners} idle`,
  };
}

interface RunnerCardsProps {
  runners: RunnerInfo[];
  loading: boolean;
  stopped: boolean;
  phone: boolean;
}

/** The size of a runner card. */
function LoadingCard() {
  return (
    <Card className="flex h-[66px] flex-col justify-center gap-2 py-3 md:h-[102px] md:py-4" aria-busy="true">
      <Skeleton className="hidden h-5 w-24 md:block" />
      <div className="flex items-center gap-4">
        <Skeleton className="size-10 rounded-full" />
        <div className="flex flex-col gap-2">
          <Skeleton className="h-4 w-16" />
          <Skeleton className="h-3 w-20" />
        </div>
      </div>
    </Card>
  );
}

export function RunnerCards({ runners, loading, stopped, phone }: RunnerCardsProps) {
  const context = useOptionalAppContext();
  const grid = 'grid shrink-0 grid-cols-1 gap-3 md:grid-cols-2 md:gap-4 xl:grid-cols-4';
  if (loading && runners.length === 0) {
    return <div className={grid}>{Array.from({ length: 4 }, (_, index) => <LoadingCard key={index} />)}</div>;
  }
  if (runners.length === 0) {
    // Only an answer of the server can say that there are none.
    if (context && context.status?.total_runners !== 0) {
      return <Card className="label-14 shrink-0 text-center text-gray-900">--</Card>;
    }
    return (
      <Card className="shrink-0 p-0 md:p-0">
        <EmptyState title="No runners configured"
          description="Configure runners in your actr config file and start the daemon to execute jobs." />
      </Card>
    );
  }
  return (
    <div className={grid}>
      {runners.map((runner, index) => (
        <RunnerCard key={`${runner.name}-${runner.repo}-${index}`} {...cardProps(runner, stopped)} isPhone={phone} />
      ))}
    </div>
  );
}

/** The newest entries, oldest first; read again whenever the runners are polled. null until there is an answer. */
function useNewestEntries(runners: RunnerInfo[]) {
  const [events, setEvents] = React.useState<RunnerEvent[] | null>(null);
  React.useEffect(() => {
    const controller = new AbortController();
    fetchRunnerEvents(EMPTY_RUNNER_FILTERS, { limit: 4 }, controller.signal)
      .then((page) => { if (!controller.signal.aborted) setEvents(page.events); })
      // The log page says why and offers to try again.
      .catch(() => { if (!controller.signal.aborted) setEvents(null); });
    return () => controller.abort();
  }, [runners]);
  return events;
}

export function RunnerLogCard({ runners, timeMode, onOpen }: {
  runners: RunnerInfo[];
  timeMode: LogTimeMode;
  onOpen: () => void;
}) {
  const events = useNewestEntries(runners);
  const dated = needsDate(events?.[0]?.at, timeMode);
  return (
    <Card className="shrink-0 overflow-hidden p-0 md:p-0">
      <CardHead title="Runner log" right={<ActionLink label="View all" onClick={onOpen} />} />
      {events?.length
        ? events.map((event) => phoneRunnerRow(event, timeMode, dated, true))
        : <p className="label-13 p-4 text-gray-900">{events ? 'No entries yet' : '--'}</p>}
    </Card>
  );
}
