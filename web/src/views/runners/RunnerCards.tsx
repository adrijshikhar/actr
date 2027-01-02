import * as React from 'react';
import { Card, RunnerCard, type RunnerCardProps } from '@/components/ui/card';
import { EmptyState, SkeletonCard } from '@/components/ui/empty-state';
import { ListRow } from '@/components/ui/phone';
import { RollingCount } from '@/components/ui/rolling-count';
import { List } from 'lucide-react';
import type { RunnerInfo } from '@/lib/api';
import { formatClockTime, type LogTimeMode } from '@/lib/format';
import { calculateSlotSummary } from '@/lib/slots';
import { EMPTY_RUNNER_FILTERS, fetchRunnerEvents } from './runnerEventsApi';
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

export function RunnerCards({ runners, loading, stopped, phone }: RunnerCardsProps) {
  const context = useOptionalAppContext();
  const grid = 'grid shrink-0 grid-cols-1 gap-3 md:grid-cols-2 md:gap-4 xl:grid-cols-4';
  if (loading && runners.length === 0) {
    return <div className={grid}>{Array.from({ length: 4 }, (_, index) => <SkeletonCard key={index} className="min-h-[168px]" />)}</div>;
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

/** Newest entry for the sub line; read again whenever the runners are polled. */
function useNewestEntry(runners: RunnerInfo[], timeMode: LogTimeMode) {
  const [text, setText] = React.useState('');
  React.useEffect(() => {
    const controller = new AbortController();
    fetchRunnerEvents(EMPTY_RUNNER_FILTERS, { limit: 1 }, controller.signal)
      .then((page) => {
        const event = page.events.at(-1);
        if (!controller.signal.aborted) setText(event ? `${formatClockTime(event.at, timeMode)} · ${event.message}` : 'No entries yet');
      })
      // The log page says why and offers to try again.
      .catch(() => { if (!controller.signal.aborted) setText(''); });
    return () => controller.abort();
  }, [runners, timeMode]);
  return text;
}

export function RunnerLogLink({ runners, timeMode, onOpen }: {
  runners: RunnerInfo[];
  timeMode: LogTimeMode;
  onOpen: () => void;
}) {
  const newest = useNewestEntry(runners, timeMode);
  return (
    <Card className="shrink-0 overflow-hidden p-0 md:p-0">
      <ListRow icon={<List className="size-4" aria-hidden="true" />} name="Runner log" sub={newest || '--'} chevron onClick={onOpen} />
    </Card>
  );
}
