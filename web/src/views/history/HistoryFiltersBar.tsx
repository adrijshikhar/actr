import { Search, X } from 'lucide-react';
import { Button, ReloadButton } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { toastCutoffLabels } from './historyBuffer';

export interface HistoryFiltersBarProps {
  searchQuery: string;
  onSearchChange: (next: string) => void;
  statusFilter: string;
  onStatusChange: (next: string) => void;
  repoFilter: string;
  onRepoChange: (next: string) => void;
  repositories: string[];
  endedSince?: string;
  onClearEndedSince: () => void;
  onReload: () => Promise<void>;
}

export function HistoryFiltersBar({
  searchQuery, onSearchChange, statusFilter, onStatusChange, repoFilter, onRepoChange,
  repositories, endedSince, onClearEndedSince, onReload,
}: HistoryFiltersBarProps) {
  const toastLabel = endedSince ? toastCutoffLabels.get(endedSince) : undefined;
  return (
    <div className="flex shrink-0 flex-wrap items-center gap-2">
      <div className="min-w-[200px] flex-1">
        <Input
          type="text"
          value={searchQuery}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder="Search by workflow or run ID"
          aria-label="Search by workflow or run ID"
          sizeVariant="small"
          leadingIcon={<Search className="h-4 w-4" aria-hidden="true" />}
        />
      </div>
      <div className="w-[180px] shrink-0">
        <Select aria-label="Status" value={statusFilter} onChange={(e) => onStatusChange(e.target.value)} sizeVariant="small">
          <option value="all">All statuses</option>
          <option value="running">Running</option>
          <option value="success">Succeeded</option>
          <option value="failed">Failed</option>
          <option value="cancelled">Cancelled</option>
          <option value="interrupted">Interrupted</option>
        </Select>
      </div>
      <div className="w-[220px] shrink-0">
        <Select aria-label="Repository" value={repoFilter} onChange={(e) => onRepoChange(e.target.value)} sizeVariant="small">
          <option value="">All repositories</option>
          {repositories.map((repo) => <option key={repo} value={repo}>{repo}</option>)}
        </Select>
      </div>
      {endedSince && (
        <Button variant="secondary" size="small" onClick={onClearEndedSince} aria-label={toastLabel ? 'Clear time filter' : 'Clear 24-hour filter'}>
          {toastLabel ?? 'Last 24 hours'} <X className="h-4 w-4" aria-hidden="true" />
        </Button>
      )}
      <ReloadButton onReload={onReload} />
    </div>
  );
}
