import { ChevronRight, Info } from 'lucide-react';
import type { RunRecord } from '@/lib/api';
import { formatRelativeTime, formatRunDuration } from '@/lib/format';
import { getStatusMeta } from '@/lib/status';
import { StatusBadge } from '@/components/ui/badge';
import { ActionLink, Card } from '@/components/ui/card';
import { CommandCopy } from '@/components/ui/controls';
import { EmptyState, SkeletonBlock, SkeletonRow } from '@/components/ui/empty-state';
import { StatusIcon } from '@/components/ui/status-icon';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Tooltip } from '@/components/ui/tooltip';

export interface DashboardRecentRunsProps {
  runs: RunRecord[];
  isLoading: boolean;
  isUnauthorized: boolean;
  isFirstStart: boolean;
  isPhone: boolean;
  onSelectRun: (runId: string) => void;
  onViewAll: () => void;
  onGetStarted: () => void;
}

const DRIVER_TOOLTIP =
  'host runs the steps on this computer. docker runs them in a container.';

function DriverHeader() {
  return (
    <span className="inline-flex items-center gap-1">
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
  );
}

function RecentRunsTableHeader() {
  return (
    <TableHeader>
      <tr>
        <TableHead className="w-[72px]">Status</TableHead>
        <TableHead>Run ID</TableHead>
        <TableHead>Workflow / Target</TableHead>
        <TableHead>Repository</TableHead>
        <TableHead>
          <DriverHeader />
        </TableHead>
        <TableHead>Duration</TableHead>
        <TableHead>Started</TableHead>
        <TableHead className="text-right">Action</TableHead>
      </tr>
    </TableHeader>
  );
}

function DesktopRunRow({ run, onSelectRun }: { run: RunRecord; onSelectRun: (id: string) => void }) {
  const meta = getStatusMeta(run.status);
  const workflowName = run.workflow || run.name || 'default';
  const repoName = run.repo_alias || run.repo || '—';

  return (
    <TableRow
      interactive
      tabIndex={0}
      onClick={() => onSelectRun(run.id)}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onSelectRun(run.id); }
      }}
    >
      <TableCell className="w-[72px]">
        <Tooltip content={meta.label}>
          <span className="inline-flex items-center"><StatusIcon status={run.status} size={16} /></span>
        </Tooltip>
      </TableCell>
      <TableCell className="font-mono font-semibold text-actr-heading whitespace-nowrap">{run.id.slice(0, 8)}</TableCell>
      <TableCell className="max-w-[220px]">
        <span className="block truncate font-medium text-actr-heading" title={workflowName}>{workflowName}</span>
      </TableCell>
      <TableCell className="max-w-[180px]">
        <span className="block truncate text-actr-muted-text" title={repoName}>{repoName}</span>
      </TableCell>
      <TableCell className="text-[11px] leading-[16px] text-actr-muted-text whitespace-nowrap">{run.driver || 'docker'}</TableCell>
      <TableCell className="tabular-nums text-actr-muted-text whitespace-nowrap">{formatRunDuration(run)}</TableCell>
      <TableCell className="text-[11px] leading-[16px] text-actr-muted-text tabular-nums whitespace-nowrap">{formatRelativeTime(run.started_at)}</TableCell>
      <TableCell className="text-right whitespace-nowrap">
        <span className="inline-flex items-center justify-end gap-0.5 text-[11px] leading-[16px] font-medium text-actr-accent-text">
          <span>View</span>
          <ChevronRight className="h-3 w-3" aria-hidden="true" />
        </span>
      </TableCell>
    </TableRow>
  );
}

function PhoneRunRows({
  runs,
  isLoading,
  onSelectRun,
}: {
  runs: RunRecord[];
  isLoading: boolean;
  onSelectRun: (id: string) => void;
}) {
  if (isLoading) {
    return (
      <div className="divide-y divide-actr-border">
        {Array.from({ length: 6 }).map((_, idx) => (
          <div key={idx} className="space-y-2 px-4 py-3">
            <SkeletonBlock className="h-5 w-44" />
            <SkeletonBlock className="h-3.5 w-32" />
          </div>
        ))}
      </div>
    );
  }
  return (
    <div className="divide-y divide-actr-border">
      {runs.map((run) => {
        const workflowName = run.workflow || run.name || 'default';
        const repoName = run.repo_alias || run.repo || '—';
        return (
          <button
            key={run.id}
            type="button"
            onClick={() => onSelectRun(run.id)}
            className="flex w-full min-h-[64px] flex-col justify-center gap-1 px-4 py-2.5 text-left transition-colors hover:bg-actr-secondary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-actr-accent cursor-pointer"
          >
            <div className="flex items-center gap-2 min-w-0 w-full">
              <StatusBadge status={run.status} />
              <span className="text-[13px] leading-[20px] font-medium text-actr-heading truncate">
                {workflowName}
              </span>
            </div>
            <div className="text-[12px] leading-[18px] text-actr-muted-text truncate w-full tabular-nums">
              {repoName} · {formatRunDuration(run)} · {formatRelativeTime(run.started_at)}
            </div>
          </button>
        );
      })}
    </div>
  );
}

function RecentRunsEmptyState({
  isFirstStart,
  onGetStarted,
}: {
  isFirstStart: boolean;
  onGetStarted: () => void;
}) {
  if (isFirstStart) {
    return (
      <EmptyState
        title="Connect a repository"
        description="Run this in the folder of the repository:"
        action={
          <div className="flex flex-col items-center gap-3">
            <CommandCopy command="actr register" />
            <ActionLink label="Get started" onClick={onGetStarted} />
          </div>
        }
      />
    );
  }
  return (
    <EmptyState
      title="No runs yet"
      description={
        <>
          Push to a connected repository, or start a workflow that has{' '}
          <code className="inline-code">runs-on: self-hosted</code>
        </>
      }
      action={<ActionLink label="Get started" onClick={onGetStarted} />}
    />
  );
}

function RecentRunsBody(props: DashboardRecentRunsProps & { recentRuns: RunRecord[] }) {
  const { recentRuns, isLoading, isUnauthorized, isFirstStart, isPhone, onSelectRun, onGetStarted } = props;

  if (isUnauthorized) {
    return (
      <div className="flex min-h-[160px] items-center justify-center text-[13px] leading-[20px] text-actr-muted-text">
        —
      </div>
    );
  }
  if (!isLoading && recentRuns.length === 0) {
    return <RecentRunsEmptyState isFirstStart={isFirstStart} onGetStarted={onGetStarted} />;
  }
  if (isPhone) {
    return <PhoneRunRows runs={recentRuns} isLoading={isLoading} onSelectRun={onSelectRun} />;
  }
  return (
    <Table>
      <RecentRunsTableHeader />
      <TableBody>
        {isLoading
          ? Array.from({ length: 6 }).map((_, idx) => <SkeletonRow key={idx} columns={8} />)
          : recentRuns.map((run) => (
              <DesktopRunRow key={run.id} run={run} onSelectRun={onSelectRun} />
            ))}
      </TableBody>
    </Table>
  );
}

export function DashboardRecentRuns(props: DashboardRecentRunsProps) {
  const recentRuns = props.runs.slice(0, 10);
  const showViewAll = !props.isLoading && !props.isUnauthorized && recentRuns.length > 0;

  return (
    <Card className="p-0 overflow-hidden">
      <div className="flex items-center justify-between border-b border-actr-border px-4 py-3">
        <h2 className="text-[15px] leading-[22px] font-semibold text-actr-heading">
          Recent runs
        </h2>
        {showViewAll && <ActionLink label="View all" onClick={props.onViewAll} />}
      </div>
      <RecentRunsBody {...props} recentRuns={recentRuns} />
    </Card>
  );
}
