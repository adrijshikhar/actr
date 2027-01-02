import { Button } from '@/components/ui/button';
import { Note } from '@/components/ui/note';
import { MAX_LOG_LIMIT } from './useStepLogs';

export function TruncatedLogsNote({ lineCount, logLimit, loadingMore, onLoadMore }: {
  lineCount: number; logLimit: number; loadingMore: boolean; onLoadMore: () => void;
}) {
  const action = logLimit < MAX_LOG_LIMIT ? (
    <Button variant="secondary" size="small" onClick={onLoadMore} pending={loadingMore} pendingLabel="Loading…">
      {`Load up to ${MAX_LOG_LIMIT.toLocaleString()} lines`}
    </Button>
  ) : undefined;
  return (
    <Note tone="amber" action={action} className="flex-none">
      Showing last {lineCount.toLocaleString()} lines. Earlier lines are not shown.
      {!action && ` Max display limit (${MAX_LOG_LIMIT.toLocaleString()}) reached.`}
    </Note>
  );
}
