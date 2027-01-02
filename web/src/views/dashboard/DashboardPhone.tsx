import type * as React from 'react';
import { ChevronRight, Cpu, MemoryStick, Power } from 'lucide-react';
import type { RunRecord, StatusResponse } from '@/lib/api';
import { formatClockTime, formatRelativeTime, formatRunDuration } from '@/lib/format';
import type { SlotSummary } from '@/lib/slots';
import { ActionLink, Card, CardHead, CountTile } from '@/components/ui/card';
import { Dot, Skeleton } from '@/components/ui/controls';
import { ListRow } from '@/components/ui/phone';
import { RollingCount } from '@/components/ui/rolling-count';
import { SlotsRing } from '@/components/ui/SlotGauge';
import { StatusIcon } from '@/components/ui/status-icon';
import { FirstStartState, NoRunsState } from './DashboardEmptyState';
import { cpuPercent, memoryUse, type DashboardCounts } from './dashboardUtils';

export interface DashboardPhoneProps {
  status: StatusResponse | null;
  runs: RunRecord[];
  slotSummary: SlotSummary;
  runnerCount: number;
  counts: DashboardCounts;
  daemonRunning: boolean;
  isLoading: boolean;
  isFirstStart: boolean;
  runsUnknown: boolean;
  lastRefreshed: Date | null;
  onSelectRun: (id: string) => void;
  onOpenRunners: () => void;
  onViewAll: () => void;
  onOpenFailed: () => void;
  onGetStarted: () => void;
}

const LIST_CARD = 'shrink-0 overflow-hidden p-0 md:p-0';

function runnersCaption(runnerCount: number) {
  return <>on <RollingCount value={runnerCount} /> {runnerCount === 1 ? 'runner' : 'runners'}</>;
}

function slotsText({ status, slotSummary, runnerCount, daemonRunning }: DashboardPhoneProps) {
  if (!status) return { head: '--', sub: '--' };
  if (!runnerCount) return { head: '--', sub: 'No runners' };
  const on = runnersCaption(runnerCount);
  if (!daemonRunning) return { head: 'Not running', sub: on };
  if (!slotSummary.hasRunners) return { head: '--', sub: on };
  return {
    head: <><RollingCount value={slotSummary.freeSlots} /> free</>,
    sub: <>{on} · <RollingCount value={slotSummary.busyRunners} /> busy</>,
  };
}

function SlotsCard(props: DashboardPhoneProps) {
  const { status, slotSummary, daemonRunning, isLoading, onOpenRunners } = props;
  if (isLoading) {
    return (
      <Card className="flex shrink-0 items-center gap-4" aria-busy="true">
        <Skeleton className="h-16 w-16 rounded-full" />
        <div className="flex flex-1 flex-col gap-3">
          <Skeleton className="h-3 w-[88px]" />
          <Skeleton className="h-6 w-24" />
          <Skeleton className="h-3 w-40" />
        </div>
      </Card>
    );
  }
  const text = slotsText(props);
  const known = Boolean(status) && daemonRunning && slotSummary.hasRunners;
  return (
    <button
      type="button"
      onClick={onOpenRunners}
      className="flex shrink-0 cursor-pointer items-center gap-4 rounded-md border bg-background-100 p-4 text-left hover:bg-gray-100"
    >
      <SlotsRing used={slotSummary.usedSlots} max={slotSummary.totalSlots} unknown={!known} />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="label-14 text-gray-900">Slots</span>
        <span className="heading-24 tabular-nums text-gray-1000">{text.head}</span>
        <span className="label-14 tabular-nums text-gray-900">{text.sub}</span>
      </span>
      <ChevronRight className="mr-[-5px] h-4 w-4 shrink-0 text-gray-900" aria-hidden="true" />
    </button>
  );
}

function Counts({ counts, isLoading, onOpenFailed }: DashboardPhoneProps) {
  return (
    <div className="grid shrink-0 grid-cols-2 gap-3">
      <CountTile label="Active jobs" figure={<RollingCount value={counts.active} />} loading={isLoading} />
      <CountTile
        label="Failed in 24 h"
        figure={<RollingCount value={counts.failed} />}
        highlightError={(counts.failed ?? 0) > 0}
        chevron
        loading={isLoading}
        onClick={counts.failed !== null ? onOpenFailed : undefined}
      />
    </div>
  );
}

function LoadingRunRows() {
  return (
    <>
      {Array.from({ length: 5 }, (_, idx) => (
        <div key={idx} className="flex h-[68px] items-center gap-3 border-t px-4 first:border-t-0">
          <Skeleton className="h-4 w-4 rounded-full" />
          <div className="flex flex-1 flex-col gap-3">
            <Skeleton className="h-3 w-40" />
            <Skeleton className="h-3 w-16" />
          </div>
          <div className="flex flex-col items-end gap-3">
            <Skeleton className="h-3 w-12" />
            <Skeleton className="h-3 w-14" />
          </div>
        </div>
      ))}
    </>
  );
}

function RunRows({ runs, onSelectRun }: Pick<DashboardPhoneProps, 'runs' | 'onSelectRun'>) {
  return (
    <>
      {runs.slice(0, 5).map((run) => (
        <ListRow
          key={run.id}
          icon={<StatusIcon status={run.status} />}
          name={run.workflow || run.name || 'default'}
          sub={run.repo_alias || run.repo || '--'}
          right={formatRunDuration(run)}
          rightSub={formatRelativeTime(run.started_at)}
          onClick={() => onSelectRun(run.id)}
        />
      ))}
    </>
  );
}

function RecentRuns({ runs, isLoading, runsUnknown, onSelectRun, onViewAll, onGetStarted }: DashboardPhoneProps) {
  const hasRuns = !isLoading && runs.length > 0;
  return (
    <Card className={LIST_CARD}>
      <CardHead title="Recent runs" right={hasRuns && <ActionLink label="View all" onClick={onViewAll} />} />
      {isLoading && <LoadingRunRows />}
      {hasRuns && <RunRows runs={runs} onSelectRun={onSelectRun} />}
      {!isLoading && !hasRuns && (runsUnknown
        ? <p className="label-14 p-4 text-center text-gray-900">--</p>
        : <NoRunsState onGetStarted={onGetStarted} />)}
    </Card>
  );
}

interface HostRowProps {
  icon: typeof Power;
  name: string;
  value: React.ReactNode;
  bar?: { percent: number; className: string };
  loading: boolean;
}

function HostRow({ icon: Icon, name, value, bar, loading }: HostRowProps) {
  if (loading) {
    return (
      <div className="flex h-[68px] flex-col justify-center gap-3 border-t px-4 first:border-t-0">
        <div className="flex justify-between">
          <Skeleton className="h-4 w-24" />
          <Skeleton className="h-4 w-16" />
        </div>
        <Skeleton className="h-1 w-full" />
      </div>
    );
  }
  return (
    <div className={`flex flex-col justify-center gap-2 border-t px-4 first:border-t-0 ${bar ? 'h-[68px]' : 'h-[52px]'}`}>
      <div className="flex items-center gap-3">
        <Icon className="h-4 w-4 shrink-0 text-gray-900" strokeWidth={1.5} aria-hidden="true" />
        <span className="label-16 flex-1 font-medium text-gray-1000">{name}</span>
        <span className="label-14 inline-flex items-center gap-3 tabular-nums text-gray-1000">{value}</span>
      </div>
      {bar && (
        <div className="pl-7">
          <div className="h-1 overflow-hidden rounded-md bg-gray-200">
            <div className={`h-full rounded-md ${bar.className}`} style={{ width: `${bar.percent}%` }} />
          </div>
        </div>
      )}
    </div>
  );
}

function HostCard({ status, daemonRunning, isLoading }: DashboardPhoneProps) {
  const cpu = cpuPercent(status);
  const memory = memoryUse(status);
  const usedUnit = memory && !memory.total.endsWith(` ${memory.unit}`) ? ` ${memory.unit}` : '';
  const daemon = status ? (
    <>
      <Dot tone={daemonRunning ? 'green' : 'red'} />
      {daemonRunning ? 'Running' : 'Stopped'}
    </>
  ) : (
    '--'
  );
  return (
    <Card className={LIST_CARD}>
      <HostRow icon={Power} name="Daemon" value={daemon} loading={isLoading} />
      <HostRow
        icon={Cpu}
        name="CPU"
        value={cpu === null ? '--' : `${cpu.toFixed(1)}%`}
        bar={cpu === null ? undefined : { percent: cpu, className: 'bg-blue-700' }}
        loading={isLoading}
      />
      <HostRow
        icon={MemoryStick}
        name="Memory"
        value={memory ? `${memory.value}${usedUnit} of ${memory.total}` : '--'}
        bar={memory ? { percent: memory.percent, className: 'bg-green-700' } : undefined}
        loading={isLoading}
      />
    </Card>
  );
}

export function DashboardPhone(props: DashboardPhoneProps) {
  if (props.isFirstStart && !props.isLoading) {
    return (
      <Card className="shrink-0 p-0 md:p-0">
        <FirstStartState isPhone onGetStarted={props.onGetStarted} />
      </Card>
    );
  }
  return (
    <>
      <SlotsCard {...props} />
      <Counts {...props} />
      <RecentRuns {...props} />
      <HostCard {...props} />
      {props.lastRefreshed && !props.isLoading && (
        <p className="label-12 shrink-0 tabular-nums text-gray-900">
          Refreshed {formatClockTime(props.lastRefreshed)}
        </p>
      )}
    </>
  );
}
