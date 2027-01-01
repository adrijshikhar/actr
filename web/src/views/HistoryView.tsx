import React, { useState, useEffect, useCallback, useRef } from 'react';
import {
  History,
  Search,
  RotateCcw,
  ChevronRight,
  ChevronLeft,
  Boxes,
  GitBranch,
  FilterX,
} from 'lucide-react';
import { fetchRuns, ApiError, type RunRecord, type RunsQueryParams } from '@/lib/api';
import type { HistoryFilters } from '@/lib/router';
import { RunsTable } from '@/components/runs/RunsTable';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input, Select } from '@/components/ui/input';
import { StateBanner } from '@/components/ui/StateBanner';
import { EmptyState } from '@/components/ui/EmptyState';
import { cn } from '@/lib/utils';

export interface HistoryViewProps {
  initialFilters?: HistoryFilters;
  onFiltersChange?: (filters: HistoryFilters) => void;
  onSelectRun: (id: string) => void;
  onAuthRequired?: () => void;
}

const PAGE_SIZE = 25;

export function HistoryView({
  initialFilters,
  onFiltersChange,
  onSelectRun,
  onAuthRequired,
}: HistoryViewProps) {
  const [runsList, setRunsList] = useState<RunRecord[]>([]);
  const [totalCount, setTotalCount] = useState<number>(0);
  const [offset, setOffset] = useState<number>(0);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const [searchQuery, setSearchQuery] = useState<string>(initialFilters?.q || '');
  const [debouncedQuery, setDebouncedQuery] = useState<string>(initialFilters?.q || '');
  const [repoFilter, setRepoFilter] = useState<string>(initialFilters?.repo || '');
  const [debouncedRepo, setDebouncedRepo] = useState<string>(initialFilters?.repo || '');
  const [statusFilter, setStatusFilter] = useState<string>(initialFilters?.status || 'all');

  const abortRef = useRef<AbortController | null>(null);
  const onAuthRequiredRef = useRef(onAuthRequired);
  onAuthRequiredRef.current = onAuthRequired;
  const onFiltersChangeRef = useRef(onFiltersChange);
  onFiltersChangeRef.current = onFiltersChange;

  // Sync inbound URL filter changes (e.g. Back/Forward or runner click-through)
  useEffect(() => {
    const nextQ = initialFilters?.q || '';
    const nextRepo = initialFilters?.repo || '';
    const nextStatus = initialFilters?.status || 'all';
    setSearchQuery((prev) => (prev === nextQ ? prev : nextQ));
    setDebouncedQuery((prev) => (prev === nextQ ? prev : nextQ));
    setRepoFilter((prev) => (prev === nextRepo ? prev : nextRepo));
    setDebouncedRepo((prev) => (prev === nextRepo ? prev : nextRepo));
    setStatusFilter((prev) => (prev === nextStatus ? prev : nextStatus));
    setOffset(0);
  }, [initialFilters?.q, initialFilters?.repo, initialFilters?.status]);

  // Debounce search query
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedQuery(searchQuery);
      setOffset(0);
    }, 300);
    return () => window.clearTimeout(timer);
  }, [searchQuery]);

  // Debounce repo filter
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedRepo(repoFilter);
      setOffset(0);
    }, 300);
    return () => window.clearTimeout(timer);
  }, [repoFilter]);

  // Push debounced filter changes to hash URL
  useEffect(() => {
    onFiltersChangeRef.current?.({
      q: debouncedQuery.trim() || undefined,
      repo: debouncedRepo.trim() || undefined,
      status: statusFilter !== 'all' ? statusFilter : undefined,
    });
  }, [debouncedQuery, debouncedRepo, statusFilter]);

  const loadData = useCallback(async () => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    setLoading(true);
    try {
      const params: RunsQueryParams = {
        limit: PAGE_SIZE,
        offset,
      };
      if (debouncedQuery.trim()) params.q = debouncedQuery.trim();
      if (statusFilter !== 'all') params.status = statusFilter;
      if (debouncedRepo.trim()) params.repo = debouncedRepo.trim();

      const res = await fetchRuns(params, controller.signal);
      if (controller.signal.aborted) return;
      setRunsList(res.runs || []);
      setTotalCount(res.total || 0);
      setError(null);
    } catch (err: unknown) {
      if (controller.signal.aborted) return;
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
        return;
      }
      setError(err instanceof Error ? err.message : 'Failed to load run history');
    } finally {
      if (!controller.signal.aborted) {
        setLoading(false);
      }
    }
  }, [offset, debouncedQuery, statusFilter, debouncedRepo]);

  useEffect(() => {
    loadData();
    return () => abortRef.current?.abort();
  }, [loadData]);

  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setDebouncedQuery(searchQuery);
    setDebouncedRepo(repoFilter);
    setOffset(0);
  };

  const handleClearFilters = () => {
    setSearchQuery('');
    setDebouncedQuery('');
    setRepoFilter('');
    setDebouncedRepo('');
    setStatusFilter('all');
    setOffset(0);
  };

  const hasActiveFilters = Boolean(
    debouncedQuery.trim() || debouncedRepo.trim() || statusFilter !== 'all'
  );

  const totalPages = Math.ceil(totalCount / PAGE_SIZE) || 1;
  const currentPage = Math.floor(offset / PAGE_SIZE) + 1;

  return (
    <div className="space-y-5">
      {/* Search & Filter Header Card */}
      <div className="rounded-geist bg-surface-1 border border-border card-pad space-y-3">
        <div className="flex flex-col sm:flex-row items-start sm:items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <History className="w-5 h-5 text-accent-foreground" />
            <h2 className="text-[16px] leading-[22px] font-semibold text-foreground tracking-tight">
              Execution History
            </h2>
            <Badge variant="neutral" className="font-mono tabular-nums text-[12px]">
              {totalCount} total
            </Badge>
          </div>

          <div className="flex items-center gap-2">
            {hasActiveFilters && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={handleClearFilters}
              >
                <FilterX className="w-3.5 h-3.5" />
                <span>Clear filters</span>
              </Button>
            )}
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={loadData}
              disabled={loading}
            >
              <RotateCcw className={cn('w-3.5 h-3.5', loading && 'animate-spin')} />
              <span>Refresh</span>
            </Button>
          </div>
        </div>

        {/* Filter Toolbar */}
        <form
          onSubmit={handleSearchSubmit}
          className="grid grid-cols-1 sm:grid-cols-12 gap-3 pt-3 border-t border-border"
        >
          <div className="sm:col-span-5 relative">
            <label htmlFor="history-search-input" className="sr-only">
              Search runs by workflow name, run ID, or commit
            </label>
            <Search className="w-3.5 h-3.5 text-muted-foreground absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
            <Input
              id="history-search-input"
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Search workflow, run ID, or commit…"
              className="pl-8 font-mono text-[12px]"
            />
          </div>

          <div className="sm:col-span-3">
            <label htmlFor="history-status-select" className="sr-only">
              Filter by run status
            </label>
            <Select
              id="history-status-select"
              aria-label="Filter by run status"
              value={statusFilter}
              onChange={(e) => {
                setStatusFilter(e.target.value);
                setOffset(0);
              }}
              className="w-full font-mono text-[12px]"
            >
              <option value="all">Status: All</option>
              <option value="queued">Status: Queued</option>
              <option value="running">Status: Running</option>
              <option value="in_progress">Status: In Progress</option>
              <option value="completed">Status: Completed</option>
              <option value="success">Status: Success</option>
              <option value="failed">Status: Failed</option>
              <option value="cancelled">Status: Cancelled</option>
              <option value="interrupted">Status: Interrupted</option>
            </Select>
          </div>

          <div className="sm:col-span-3 relative">
            <label htmlFor="history-repo-input" className="sr-only">
              Filter by repository
            </label>
            <GitBranch className="w-3.5 h-3.5 text-muted-foreground absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
            <Input
              id="history-repo-input"
              type="text"
              value={repoFilter}
              onChange={(e) => setRepoFilter(e.target.value)}
              placeholder="Filter by repo…"
              className="pl-8 font-mono text-[12px]"
            />
          </div>

          <div className="sm:col-span-1">
            <Button type="submit" variant="primary" size="default" className="w-full">
              Filter
            </Button>
          </div>
        </form>
      </div>

      {error && (
        <StateBanner
          variant="error"
          title="Failed to load execution history"
          message={error}
          onRetry={loadData}
        />
      )}

      {/* Runs Table / Distinct Empty States */}
      {!error && !loading && runsList.length === 0 ? (
        hasActiveFilters ? (
          <EmptyState
            icon={Boxes}
            title="No Matching Execution Records"
            description="No workflow runs matched your active search or filter criteria."
            actionLabel="Clear filters"
            onAction={handleClearFilters}
          />
        ) : (
          <EmptyState
            icon={Boxes}
            title="No Execution Records Yet"
            description="Trigger a workflow with actr run to record execution history and telemetry."
          />
        )
      ) : (
        <div className="space-y-3">
          <RunsTable
            runs={runsList}
            loading={loading}
            onSelectRun={onSelectRun}
            skeletonRows={8}
          />

          {/* Pagination Bar */}
          <div className="rounded-geist bg-surface-1 border border-border px-4 py-2.5 flex flex-wrap items-center justify-between gap-2 text-[12px] font-mono tabular-nums text-foreground-secondary">
            <div>
              Showing{' '}
              <span className="text-foreground font-semibold">
                {totalCount > 0 ? offset + 1 : 0}
              </span>{' '}
              to{' '}
              <span className="text-foreground font-semibold">
                {Math.min(offset + PAGE_SIZE, totalCount)}
              </span>{' '}
              of <span className="text-foreground font-semibold">{totalCount}</span> runs
            </div>

            <div className="flex items-center gap-2">
              <span className="text-muted-foreground text-[11px]">
                Page {currentPage} of {totalPages}
              </span>

              <div className="flex items-center gap-1">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setOffset((prev) => Math.max(prev - PAGE_SIZE, 0))}
                  disabled={offset === 0 || loading}
                  aria-label="Previous page"
                >
                  <ChevronLeft className="w-3.5 h-3.5" />
                </Button>

                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setOffset((prev) => prev + PAGE_SIZE)}
                  disabled={offset + PAGE_SIZE >= totalCount || loading}
                  aria-label="Next page"
                >
                  <ChevronRight className="w-3.5 h-3.5" />
                </Button>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
