import { useCallback, useEffect, useState } from 'react';
import { Terminal } from 'lucide-react';
import { useAppContext } from '@/context/AppContext';
import { isRunningStatus } from '@/lib/status';
import { StatusBadge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { EmptyState } from '@/components/ui/empty-state';
import { Note } from '@/components/ui/note';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { cn } from '@/lib/utils';
import { TopBarExtra, useTopBar } from '@/components/shell/TopBarSlots';
import { DetailsCard } from './run-detail/DetailsCard';
import { formatFailedStepSummary } from './run-detail/metrics';
import { PhoneRunHead } from './run-detail/PhoneRunHead';
import { RunLogs } from './run-detail/RunLogs';
import { RunMetricsTab } from './run-detail/RunMetricsTab';
import { StepBar, StepsPanel } from './run-detail/StepsPanel';
import { runFacts } from './run-detail/runText';
import { useRunDetail } from './run-detail/useRunDetail';

export interface RunDetailViewProps {
  runId: string | null;
  onBack: () => void;
}

type RunTab = 'logs' | 'metrics';

const PANEL = 'flex min-h-0 min-w-0 flex-1 flex-col data-[state=inactive]:hidden';

function RunTabs({ isPhone = false }: { isPhone?: boolean }) {
  return (
    // Edge to edge of the page: the desktop takes back the padding of `main`.
    <TabsList className={cn('flex-none', !isPhone && '-mx-4')}>
      <TabsTrigger value="logs">Logs</TabsTrigger>
      <TabsTrigger value="metrics">Metrics</TabsTrigger>
    </TabsList>
  );
}

/** The run with its logs, shared by both layouts. */
function useRunScreen(runId: string | null, tab: RunTab) {
  const { logTimes, isPhone, refreshHandlerRef, status } = useAppContext();
  const detail = useRunDetail(runId, tab === 'metrics');
  const { loadRunData } = detail;
  const refreshStep = detail.stepLogs.refresh;
  const reload = useCallback(async () => {
    await Promise.all([loadRunData(), refreshStep()]);
  }, [loadRunData, refreshStep]);

  useEffect(() => {
    refreshHandlerRef.current = reload;
    return () => {
      if (refreshHandlerRef.current === reload) refreshHandlerRef.current = null;
    };
  }, [refreshHandlerRef, reload]);

  const isRunning = isRunningStatus(detail.run?.status);
  const logs = <RunLogs detail={detail} isPhone={isPhone} isRunning={isRunning} logTimes={logTimes} onReload={reload} />;
  const metrics = (
    <RunMetricsTab run={detail.run} metrics={detail.metrics} isPhone={isPhone} logTimes={logTimes}
      cpuCores={status?.cpu_cores} hostMemTotal={status?.host_mem_total} />
  );
  return { detail, isPhone, logTimes, logs, metrics };
}

type RunScreen = ReturnType<typeof useRunScreen>;

function PhoneRun({ screen: { detail, logTimes, logs, metrics }, tab, onTab }: { screen: RunScreen; tab: RunTab; onTab: (tab: RunTab) => void }) {
  return (
    <Tabs value={tab} onValueChange={(v) => onTab(v as RunTab)} className="flex min-h-[480px] flex-1 flex-col contain-[size]">
      <PhoneRunHead run={detail.run} steps={detail.steps} isLive={detail.isStreamOpen} />
      <div className="relative flex flex-none flex-col">
        <RunTabs isPhone />
        {tab === 'logs' && <span className="label-13 absolute inset-y-0 right-4 flex items-center text-gray-900">{logTimes === 'utc' ? 'UTC' : 'Local'}</span>}
      </div>
      <TabsContent value="logs" className={PANEL}>
        <StepBar run={detail.run} steps={detail.steps} selectedStepId={detail.selectedStepId} onSelectStep={detail.selectStep}
          shownLines={detail.shownLines} />
        {logs}
      </TabsContent>
      <TabsContent value="metrics" className={`${PANEL} overflow-y-auto`}>{metrics}</TabsContent>
    </Tabs>
  );
}

function DesktopRun({ runId, screen: { detail, logs, metrics }, tab, onTab }: {
  runId: string; screen: RunScreen; tab: RunTab; onTab: (tab: RunTab) => void;
}) {
  const failed = formatFailedStepSummary(detail.run?.status, detail.steps);
  return (
    <Tabs value={tab} onValueChange={(v) => onTab(v as RunTab)} className="flex flex-1 flex-col gap-4">
      <RunTabs />
      <div className="flex min-h-[640px] flex-1 flex-col gap-4 contain-[size] lg:min-h-[420px] lg:flex-row">
        <div className="flex flex-none flex-col gap-4 lg:min-h-0 lg:w-[312px] xl:w-[360px]">
          <DetailsCard runId={runId} run={detail.run} />
          <StepsPanel steps={detail.steps} selectedStepId={detail.selectedStepId} onSelectStep={detail.selectStep} shownLines={detail.shownLines} />
        </div>
        <TabsContent value="logs" className={`${PANEL} gap-4`}>
          {failed && <Note tone="red" filled className="flex-none">{failed}</Note>}
          {logs}
        </TabsContent>
        <TabsContent value="metrics" className={`${PANEL} gap-4 overflow-y-auto`}>{metrics}</TabsContent>
      </div>
    </Tabs>
  );
}

function NoRunSelected({ onBack }: { onBack: () => void }) {
  return (
    <EmptyState icon={<Terminal />} title="No run selected"
      description="Select a workflow run from History or Dashboard to view execution details."
      action={<Button variant="secondary" onClick={onBack}>Back to History</Button>} />
  );
}

export function RunDetailView({ runId, onBack }: RunDetailViewProps) {
  const [tab, setTab] = useState<RunTab>('logs');
  const screen = useRunScreen(runId, tab);
  const { detail, isPhone } = screen;
  const run = detail.run;
  useTopBar({
    title: runId ? run?.workflow || run?.name || runId.slice(0, 8) : undefined,
    sub: runId ? runFacts(run) : undefined,
    onBack,
  });

  if (!runId) return <NoRunSelected onBack={onBack} />;

  return (
    // The phone layout goes edge to edge: it takes back the page padding.
    <div className={isPhone ? '-m-4 flex flex-1 flex-col' : '-mt-4 flex flex-1 flex-col gap-4'}>
      {!isPhone && run && <TopBarExtra><StatusBadge status={run.status} /></TopBarExtra>}
      {detail.error && (
        <Note tone="red" filled className={isPhone ? 'm-4 mb-0 flex-none' : 'mt-4 flex-none'}
          action={<Button variant="secondary" size="small" onClick={onBack}>Back to History</Button>}>
          {detail.error}
        </Note>
      )}
      {isPhone
        ? <PhoneRun screen={screen} tab={tab} onTab={setTab} />
        : <DesktopRun runId={runId} screen={screen} tab={tab} onTab={setTab} />}
    </div>
  );
}
