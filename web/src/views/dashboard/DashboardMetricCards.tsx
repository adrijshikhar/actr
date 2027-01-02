import { Cpu, MemoryStick, Power } from 'lucide-react';
import type { StatusResponse } from '@/lib/api';
import { formatAppVersion, formatDuration } from '@/lib/format';
import type { SlotSummary } from '@/lib/slots';
import { MetricCard, type MetricCardProps } from '@/components/ui/card';
import { Dot, Skeleton } from '@/components/ui/controls';
import { RollingCount } from '@/components/ui/rolling-count';
import { SlotsRing } from '@/components/ui/SlotGauge';
import { cpuPercent, memoryUse } from './dashboardUtils';

export interface DashboardMetricGridProps {
  /** null while not signed in: every figure is `--`. */
  status: StatusResponse | null;
  slotSummary: SlotSummary;
  runnerCount: number;
  daemonRunning: boolean;
  isLoading: boolean;
  onOpenRunners: () => void;
  onOpenVitals: () => void;
  onOpenDaemonSettings: () => void;
}

const SLOTS_TOOLTIP =
  'One slot runs one job. The config file sets the slots for each runner and a limit for all of them.';

const CARD = 'h-[204px]';

function LoadingBody({ bar = false }: { bar?: boolean }) {
  return (
    <div className="flex flex-1 flex-col" aria-busy="true">
      <div className="mt-4 flex h-10 items-center"><Skeleton className="h-6 w-24" /></div>
      <div className="mt-1 flex h-5 items-center"><Skeleton className="h-3 w-[120px]" /></div>
      <div className="flex-1" />
      {bar && <Skeleton className="h-1 w-full" />}
      <div className="mt-3 flex h-5 items-center justify-between">
        <Skeleton className="h-3 w-[72px]" />
        <Skeleton className="h-3 w-20" />
      </div>
    </div>
  );
}

function icon(Icon: typeof Power) {
  return <Icon className="h-4 w-4" strokeWidth={1.5} aria-hidden="true" />;
}

function runnersCaption(runnerCount: number) {
  return <>on <RollingCount value={runnerCount} /> {runnerCount === 1 ? 'runner' : 'runners'}</>;
}

function slotsBody(props: DashboardMetricGridProps): Partial<MetricCardProps> {
  const { status, slotSummary, runnerCount, daemonRunning, onOpenRunners } = props;
  if (!status) return { figure: '--' };
  if (!runnerCount) return { figure: '--', caption: 'No runners' };
  const caption = runnersCaption(runnerCount);
  const footLink = { label: 'Runners', onClick: onOpenRunners };
  if (!daemonRunning) return { figure: '--', caption, footLeft: 'No jobs run', footLink };
  if (!slotSummary.hasRunners) return { figure: '--', caption, footLink };
  return {
    figure: <RollingCount value={slotSummary.freeSlots} />,
    unit: 'free',
    caption,
    footLeft: <><RollingCount value={slotSummary.busyRunners} /> busy · <RollingCount value={slotSummary.idleRunners} /> idle</>,
    footLink,
  };
}

function SlotsCard(props: DashboardMetricGridProps) {
  const { status, slotSummary, daemonRunning, isLoading } = props;
  const known = Boolean(status) && daemonRunning && slotSummary.hasRunners;
  return (
    <div className="relative">
      <MetricCard title="Slots" className={CARD} infoTooltip={SLOTS_TOOLTIP} {...(isLoading ? {} : slotsBody(props))}>
        {isLoading ? <LoadingBody /> : undefined}
      </MetricCard>
      <div className="absolute right-6 top-14">
        {isLoading ? (
          <Skeleton className="h-16 w-16 rounded-full" />
        ) : (
          <SlotsRing used={slotSummary.usedSlots} max={slotSummary.totalSlots} unknown={!known} />
        )}
      </div>
    </div>
  );
}

function daemonBody(props: DashboardMetricGridProps): Partial<MetricCardProps> {
  const { status, daemonRunning, onOpenDaemonSettings } = props;
  if (!status) return { figure: '--' };
  const foot = daemonRunning
    ? `Up ${formatDuration(status.uptime_seconds, { allowZero: true })}`
    : 'Not running';
  return {
    figure: daemonRunning ? 'Running' : 'Stopped',
    caption: `actr ${formatAppVersion(status.version).display}`,
    footLeft: (
      <span className="inline-flex items-center gap-2">
        <Dot tone={daemonRunning ? 'green' : 'red'} />
        <span>{foot}</span>
      </span>
    ),
    footLink: { label: 'Manage', onClick: onOpenDaemonSettings },
  };
}

function cpuBody({ status, onOpenVitals }: DashboardMetricGridProps): Partial<MetricCardProps> {
  const cpu = cpuPercent(status);
  if (cpu === null) return { figure: '--' };
  return {
    figure: cpu.toFixed(1),
    unit: '%',
    caption: 'All cores, live',
    progress: { percent: cpu, tone: 'accent' },
    footLeft: `${(100 - cpu).toFixed(1)}% idle`,
    footLink: { label: 'Live graph', onClick: onOpenVitals },
  };
}

function memoryBody({ status, onOpenVitals }: DashboardMetricGridProps): Partial<MetricCardProps> {
  const memory = memoryUse(status);
  if (!memory) return { figure: '--' };
  return {
    figure: memory.value,
    unit: `${memory.unit} of ${memory.total}`,
    caption: 'In use now',
    progress: { percent: memory.percent, tone: 'ok' },
    footLeft: `${memory.percent}% used`,
    footLink: { label: 'Live graph', onClick: onOpenVitals },
  };
}

export function DashboardMetricGrid(props: DashboardMetricGridProps) {
  const { isLoading } = props;
  const plain = [
    { title: 'Daemon', icon: icon(Power), body: daemonBody, bar: false },
    { title: 'Host CPU', icon: icon(Cpu), body: cpuBody, bar: true },
    { title: 'Host memory', icon: icon(MemoryStick), body: memoryBody, bar: true },
  ];
  return (
    <div className="grid shrink-0 grid-cols-2 gap-4 xl:grid-cols-4">
      <SlotsCard {...props} />
      {plain.map((card) => (
        <MetricCard key={card.title} title={card.title} icon={card.icon} className={CARD} {...(isLoading ? {} : card.body(props))}>
          {isLoading ? <LoadingBody bar={card.bar} /> : undefined}
        </MetricCard>
      ))}
    </div>
  );
}
