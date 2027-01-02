import { LogViewer } from '@/components/LogViewer';
import type { LogTimeMode } from '@/lib/format';
import { normalizeStatus } from '@/lib/status';
import { TruncatedLogsNote } from './TruncatedLogsNote';
import { stepName, stepStatus } from './runText';
import { DEFAULT_LOG_LIMIT, type useRunDetail } from './useRunDetail';

export interface RunLogsProps {
  detail: ReturnType<typeof useRunDetail>;
  isPhone: boolean;
  isRunning: boolean;
  logTimes: LogTimeMode;
  onReload: () => Promise<void>;
}

function truncation(detail: RunLogsProps['detail']) {
  if (detail.selectedStepId) {
    const tail = detail.stepLogs.current;
    return tail?.truncated
      ? { logLimit: tail.limit ?? DEFAULT_LOG_LIMIT, loadingMore: Boolean(tail.loadingMore), onLoadMore: () => void detail.stepLogs.loadMore() }
      : null;
  }
  return detail.logsTruncated
    ? { logLimit: detail.logLimit, loadingMore: detail.loadingMoreLogs, onLoadMore: () => void detail.handleLoadMoreLogs() }
    : null;
}

export function RunLogs({ detail, isPhone, isRunning, logTimes, onReload }: RunLogsProps) {
  const cut = truncation(detail);
  const index = detail.steps.findIndex((step) => step.id === detail.selectedStepId);
  const step = detail.steps[index];
  const stepWaits = !step || ['running', 'waiting'].includes(normalizeStatus(stepStatus(step)));
  return (
    <>
      {cut && (
        <div className={isPhone ? 'flex flex-none flex-col px-4 py-2' : 'contents'}>
          <TruncatedLogsNote lineCount={detail.displayedLogs.length} {...cut} />
        </div>
      )}
      <LogViewer
        logs={detail.displayedLogs}
        source={detail.selectedStepId}
        title={index < 0 ? undefined : stepName(detail.steps[index], index)}
        isLoading={detail.selectedStepId ? !detail.stepLogs.current : detail.loading}
        isStreaming={detail.isStreamOpen}
        isWaiting={isRunning && stepWaits}
        logTimes={logTimes}
        isPhone={isPhone}
        onReload={onReload}
        emptyMessage="No output received for this step."
      />
    </>
  );
}
