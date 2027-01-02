import type { RunRecord } from '@/lib/api';
import { useOptionalAppContext } from './runners/useOptionalAppContext';
import { DesktopHistory } from './history/DesktopHistory';
import { PhoneHistory } from './history/PhoneHistory';
import { useHistoryFilters } from './history/useHistoryFilters';

export interface HistoryViewProps {
  runs?: RunRecord[];
  onSelectRun: (id: string) => void;
  onRefresh?: () => void;
}

export function HistoryView({ runs: initialRuns = [], onSelectRun, onRefresh }: HistoryViewProps) {
  const ctx = useOptionalAppContext();
  const filterState = useHistoryFilters(ctx);

  if (ctx?.isUnauthorized) return <p className="text-gray-900">--</p>;
  if (ctx?.isPhone) {
    return <PhoneHistory {...filterState} onSelectRun={onSelectRun} onRefresh={onRefresh} />;
  }
  return <DesktopHistory {...filterState} initialRuns={initialRuns} onSelectRun={onSelectRun} onRefresh={onRefresh} />;
}
