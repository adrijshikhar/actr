import { ChevronRight, Info } from 'lucide-react';
import { StatusBadge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { EmptyState, SkeletonBlock, SkeletonRow } from '@/components/ui/empty-state';
import { StatusIcon } from '@/components/ui/status-icon';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Tooltip } from '@/components/ui/tooltip';
import type { RunRecord } from '@/lib/api';
import { formatRelativeTime, formatRunDuration } from '@/lib/format';
import { getStatusMeta } from '@/lib/status';

const DRIVER_TOOLTIP = 'host runs the steps on this computer. docker runs them in a container.';

export interface HistoryTableProps {
  runs: RunRecord[];
  loading: boolean;
  isPhone: boolean;
  hasFilters: boolean;
  onSelectRun: (id: string) => void;
  onClearFilters: () => void;
}

function DesktopRunRow({ run, onSelectRun }: { run: RunRecord; onSelectRun: (id: string) => void }) {
  const statusMeta = getStatusMeta(run.status);
  const workflowLabel = run.workflow || run.name || '—';
  const repoLabel = run.repo_alias || run.repo || '—';
  const repoFull = run.repo || run.repo_alias || '';
  return (
    <TableRow
      interactive
      tabIndex={0}
      aria-label={`View run ${workflowLabel}`}
      className="group"
      onClick={() => onSelectRun(run.id)}
      onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onSelectRun(run.id); } }}
    >
      <TableCell className="w-[72px]">
        <Tooltip content={statusMeta.label}>
          <span className="inline-flex items-center justify-center"><StatusIcon status={run.status} size={16} /></span>
        </Tooltip>
      </TableCell>
      <TableCell className="font-mono font-medium text-actr-heading whitespace-nowrap">{run.id.slice(0, 8)}</TableCell>
      <TableCell className="max-w-[240px] truncate font-medium text-actr-heading" title={workflowLabel}>{workflowLabel}</TableCell>
      <TableCell className="max-w-[180px] truncate text-actr-muted-text" title={repoFull}>{repoLabel}</TableCell>
      <TableCell className="text-[11px] leading-[16px] text-actr-muted-text whitespace-nowrap">{run.driver || '—'}</TableCell>
      <TableCell className="text-actr-fg tabular-nums whitespace-nowrap">{formatRunDuration(run)}</TableCell>
      <TableCell className="text-[11px] leading-[16px] text-actr-muted-text tabular-nums whitespace-nowrap">{formatRelativeTime(run.started_at)}</TableCell>
      <TableCell className="text-right whitespace-nowrap">
        <span className="inline-flex items-center gap-0.5 text-[11px] leading-[16px] font-medium text-actr-accent-text group-hover:underline">
          <span>View</span>
          <ChevronRight className="h-3 w-3" aria-hidden="true" />
        </span>
      </TableCell>
    </TableRow>
  );
}

function PhoneRunRow({ run, onSelectRun }: { run: RunRecord; onSelectRun: (id: string) => void }) {
  const workflowLabel = run.workflow || run.name || '—';
  const repoLabel = run.repo_alias || run.repo || '—';
  const durationLabel = formatRunDuration(run);
  const startedLabel = formatRelativeTime(run.started_at);

  return (
    <button
      type="button"
      onClick={() => onSelectRun(run.id)}
      className="flex min-h-[64px] w-full flex-col justify-center gap-1 px-4 py-2.5 text-left transition-colors hover:bg-actr-secondary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-actr-accent"
    >
      <div className="flex items-center gap-2 min-w-0 w-full">
        <StatusBadge status={run.status} />
        <span className="truncate text-[13px] leading-[20px] font-medium text-actr-heading">{workflowLabel}</span>
      </div>
      <div className="truncate text-[12px] leading-[18px] text-actr-muted-text tabular-nums">
        {repoLabel} · {durationLabel} · {startedLabel}
      </div>
    </button>
  );
}

function DesktopTableHeader() {
  return (
    <TableHeader className="sticky top-0 z-10">
      <tr>
        <TableHead className="w-[72px]">Status</TableHead>
        <TableHead>Run ID</TableHead>
        <TableHead>Workflow</TableHead>
        <TableHead>Repository</TableHead>
        <TableHead>
          <span className="inline-flex items-center gap-1.5">
            <span>Driver</span>
            <Tooltip content={DRIVER_TOOLTIP} mode="explanation">
              <button
                type="button"
                aria-label="Driver info"
                className="hidden md:inline-flex h-4 w-4 items-center justify-center rounded-full text-actr-muted-text hover:text-actr-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent"
              >
                <Info className="h-3.5 w-3.5" aria-hidden="true" />
              </button>
            </Tooltip>
          </span>
        </TableHead>
        <TableHead>Duration</TableHead>
        <TableHead>Started</TableHead>
        <TableHead className="text-right">Action</TableHead>
      </tr>
    </TableHeader>
  );
}

export function HistoryTable({ runs, loading, isPhone, hasFilters, onSelectRun, onClearFilters }: HistoryTableProps) {
  if (!loading && runs.length === 0) {
    return (
      <div className="flex flex-1 items-center justify-center">
        <EmptyState
          title={hasFilters ? 'No runs found' : 'No runs yet'}
          description={hasFilters ? 'No runs match these filters.' : undefined}
          action={hasFilters && <Button variant="outline" size={isPhone ? 'phone' : 'default'} onClick={onClearFilters}>Clear filters</Button>}
        />
      </div>
    );
  }

  return (
    <div className="flex-1 min-h-0 overflow-y-auto">
      <div className="hidden md:block">
        <Table>
          <DesktopTableHeader />
          <TableBody>
            {loading && runs.length === 0
              ? Array.from({ length: 6 }).map((_, idx) => <SkeletonRow key={idx} columns={8} />)
              : runs.map((run) => <DesktopRunRow key={run.id} run={run} onSelectRun={onSelectRun} />)}
          </TableBody>
        </Table>
      </div>
      <div className="divide-y divide-actr-border md:hidden">
        {loading && runs.length === 0
          ? Array.from({ length: 6 }).map((_, idx) => (
              <div key={idx} className="flex min-h-[64px] flex-col justify-center gap-2 px-4 py-2.5">
                <SkeletonBlock className="h-4 w-48" />
                <SkeletonBlock className="h-3.5 w-36" />
              </div>
            ))
          : runs.map((run) => <PhoneRunRow key={run.id} run={run} onSelectRun={onSelectRun} />)}
      </div>
    </div>
  );
}
