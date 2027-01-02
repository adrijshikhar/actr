import { useEffect, useState } from 'react';
import { Activity, AlertTriangle, Terminal } from 'lucide-react';
import { useAppContext } from '@/context/AppContext';
import { isRunningStatus } from '@/lib/status';
import { cn } from '@/lib/utils';
import { LogViewer } from '@/components/LogViewer';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { RunHeaderCard } from './run-detail/RunHeaderCard';
import { RunMetricsTab } from './run-detail/RunMetricsTab';
import { StepsPanel } from './run-detail/StepsPanel';
import { DEFAULT_LOG_LIMIT, MAX_LOG_LIMIT, useRunDetail } from './run-detail/useRunDetail';

export interface RunDetailViewProps {
  runId: string | null;
  onBack: () => void;
}

function TruncatedLogsBanner({
  lineCount, logLimit, loadingMore, onLoadMore, isPhone,
}: {
  lineCount: number; logLimit: number; loadingMore: boolean; onLoadMore: () => void; isPhone: boolean;
}) {
  return (
    <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-actr border border-actr-warn-line bg-actr-warn-bg px-3 py-2 text-[12px] leading-[16px] text-actr-warn">
      <div className="flex items-center gap-2 min-w-0">
        <AlertTriangle className="h-3.5 w-3.5 flex-shrink-0" aria-hidden="true" />
        <span>Showing last {lineCount.toLocaleString()} log lines — earlier lines were truncated.</span>
      </div>
      {logLimit < MAX_LOG_LIMIT ? (
        <Button variant="outline" size={isPhone ? "phone" : "default"} onClick={onLoadMore} pending={loadingMore} pendingLabel="Loading…">
          {`Load up to ${MAX_LOG_LIMIT.toLocaleString()} lines`}
        </Button>
      ) : (
        <span className="text-[11px] text-actr-warn">Max display limit ({MAX_LOG_LIMIT.toLocaleString()}) reached</span>
      )}
    </div>
  );
}

function NoRunSelected({ isPhone, onBack }: { isPhone: boolean; onBack: () => void }) {
  return (
    <Card className="p-12 text-center space-y-3">
      <Terminal className="w-10 h-10 mx-auto text-actr-muted-text" aria-hidden="true" />
      <h3 className="text-[15px] leading-[22px] font-semibold text-actr-heading">No run selected</h3>
      <p className="text-[13px] leading-[20px] text-actr-muted-text">
        Select a workflow run from History or Dashboard to view execution details.
      </p>
      <Button variant="outline" size={isPhone ? 'phone' : 'default'} onClick={onBack}>Back to History</Button>
    </Card>
  );
}

function RunLogsTab({
  detail, isPhone, isRunning, logTimes,
}: {
  detail: ReturnType<typeof useRunDetail>;
  isPhone: boolean;
  isRunning: boolean;
  logTimes: 'local' | 'utc';
}) {
  return (
    <div className="h-full min-h-0 flex flex-col md:gap-4 lg:grid lg:grid-cols-[312px_minmax(0,1fr)]">
      {!isPhone && (
        <StepsPanel steps={detail.steps} selectedStepId={detail.selectedStepId} onSelectStep={detail.selectStep} isPhone={false} className="max-h-[35%] lg:max-h-none lg:h-full" />
      )}
      <div className="flex-1 flex flex-col min-h-0 min-w-0">
        {(detail.selectedStepId ? detail.stepLogs.current?.truncated : detail.logsTruncated) && (
          <TruncatedLogsBanner isPhone={isPhone} lineCount={detail.displayedLogs.length}
            logLimit={detail.selectedStepId ? detail.stepLogs.current?.limit ?? DEFAULT_LOG_LIMIT : detail.logLimit}
            loadingMore={detail.selectedStepId ? Boolean(detail.stepLogs.current?.loadingMore) : detail.loadingMoreLogs}
            onLoadMore={() => void (detail.selectedStepId ? detail.stepLogs.loadMore() : detail.handleLoadMoreLogs())} />
        )}
        <LogViewer
          logs={detail.displayedLogs}
          isLoading={detail.loading}
          isStreaming={detail.isStreamOpen}
          isWaiting={isRunning}
          logTimes={logTimes}
          isPhone={isPhone}
          emptyMessage="No output received for this step."
          className="flex-1 min-h-0"
        />
      </div>
    </div>
  );
}

export function RunDetailView({ runId, onBack }: RunDetailViewProps) {
  const { logTimes, isPhone, refreshHandlerRef, status } = useAppContext();
  const [activeTab, setActiveTab] = useState<'logs' | 'metrics'>('logs');
  const detail = useRunDetail(runId, isPhone);

  useEffect(() => {
    const refresh = async () => {
      await Promise.all([detail.loadRunData(), detail.stepLogs.refresh()]);
    };
    refreshHandlerRef.current = refresh;
    return () => {
      if (refreshHandlerRef.current === refresh) refreshHandlerRef.current = null;
    };
  }, [refreshHandlerRef, detail.loadRunData, detail.stepLogs.refresh]);

  if (!runId) return <NoRunSelected isPhone={isPhone} onBack={onBack} />;

  const isRunning = isRunningStatus(detail.run?.status);

  return (
    <div className={cn('flex flex-col min-h-0', activeTab === 'logs' && !isPhone && 'md:h-[calc(100vh-140px)] min-h-[640px] lg:min-h-[420px]')}>
      {detail.error && <div role="alert" className="mb-3 text-actr-err">{detail.error} <Button variant="outline" onClick={onBack}>Back to History</Button></div>}
      <RunHeaderCard runId={runId} run={detail.run} steps={detail.steps} isPhone={isPhone} onBack={onBack} />
      {isPhone && activeTab === 'logs' && (
        <StepsPanel steps={detail.steps} selectedStepId={detail.selectedStepId} onSelectStep={detail.selectStep} isPhone={true} className="mt-3 max-h-[300px]" />
      )}
      <Tabs value={activeTab} onValueChange={(v) => setActiveTab(v as 'logs' | 'metrics')} className="flex-1 flex flex-col min-h-0">
        <TabsList className="my-4 w-fit flex-shrink-0">
          <TabsTrigger value="logs"><Terminal className="h-3.5 w-3.5" aria-hidden="true" /><span>Logs</span></TabsTrigger>
          <TabsTrigger value="metrics"><Activity className="h-3.5 w-3.5" aria-hidden="true" /><span>Metrics</span></TabsTrigger>
        </TabsList>
        <TabsContent value="logs" className="flex-1 min-h-0 mt-0">
          <RunLogsTab detail={detail} isPhone={isPhone} isRunning={isRunning} logTimes={logTimes} />
        </TabsContent>
        <TabsContent value="metrics" className="mt-0">
          <RunMetricsTab cpuCores={status?.cpu_cores} run={detail.run} metrics={detail.metrics} isPhone={isPhone} logTimes={logTimes} />
        </TabsContent>
      </Tabs>
    </div>
  );
}
