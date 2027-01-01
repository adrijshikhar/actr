import { Search, X } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';

export interface HistoryFiltersBarProps {
  searchQuery: string;
  onSearchChange: (next: string) => void;
  statusFilter: string;
  onStatusChange: (next: string) => void;
  repoFilter: string;
  onRepoChange: (next: string) => void;
  repositories: string[];
  isPhone?: boolean;
  onClearEndedSince?: () => void;
}

export function HistoryFiltersBar({
  searchQuery,
  onSearchChange,
  statusFilter,
  onStatusChange,
  repoFilter,
  onRepoChange,
  repositories,
  isPhone = false,
  onClearEndedSince,
}: HistoryFiltersBarProps) {
  const sizeVariant = isPhone ? 'phone' : 'default';
  return (
    <div className="flex flex-col gap-2 md:flex-row md:items-center shrink-0">
      <div className="flex-1 min-w-0">
        <Input
          type="text"
          value={searchQuery}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder="Search by workflow or run ID"
          aria-label="Search by workflow or run ID"
          sizeVariant={sizeVariant}
          className="h-11 md:h-8"
          leadingIcon={<Search className="h-3.5 w-3.5" aria-hidden="true" />}
        />
      </div>
      <div className="w-full md:w-[200px] flex-shrink-0">
        <Select aria-label="Status" value={statusFilter} onChange={(e) => onStatusChange(e.target.value)} sizeVariant={sizeVariant} className="h-11 md:h-8">
          <option value="all">All statuses</option>
          <option value="running">Running</option>
          <option value="success">Succeeded</option>
          <option value="failed">Failed</option>
          <option value="interrupted">Interrupted</option>
        </Select>
      </div>
      <div className="w-full md:w-[240px] flex-shrink-0">
        <Select aria-label="Repository" value={repoFilter} onChange={(e) => onRepoChange(e.target.value)} sizeVariant={sizeVariant} className="h-11 md:h-8">
          <option value="">All repositories</option>
          {repositories.map((repo) => <option key={repo} value={repo}>{repo}</option>)}
        </Select>
      </div>
      {onClearEndedSince && (
        <Button variant="outline" size={sizeVariant} onClick={onClearEndedSince} aria-label="Clear 24-hour filter">
          Last 24 hours <X className="h-3.5 w-3.5" aria-hidden="true" />
        </Button>
      )}
    </div>
  );
}
