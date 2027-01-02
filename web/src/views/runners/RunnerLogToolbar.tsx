import * as React from 'react';
import { Check, Copy, Maximize2, Minimize2, Search } from 'lucide-react';
import { IconButton, ReloadButton } from '@/components/ui/button';
import { Dot } from '@/components/ui/controls';
import { DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { LEVEL_OPTIONS, zoneLabel } from './logFormat';
import type { LogTimeMode } from '@/lib/format';
import type { RunnerEventFilters } from './runnerEventsApi';

interface RunnerLogToolbarProps {
  titleId: string;
  runners: string[];
  filters: RunnerEventFilters;
  setFilters: (filters: Partial<RunnerEventFilters>) => void;
  live: boolean;
  timeMode: LogTimeMode;
  loading: boolean;
  reload: () => void;
  fullScreen: boolean;
  toggleFullScreen: () => void;
  screenButton: React.Ref<HTMLButtonElement>;
  copy: () => void;
  copied: boolean;
  copyDisabled: boolean;
}

function RunnerLogFilters({ filters, setFilters, runners }: RunnerLogToolbarProps) {
  return (
    <>
      <div className="w-[220px] min-w-0">
        <Input type="search" sizeVariant="small" aria-label="Search entries" placeholder="Search entries" value={filters.q}
          onChange={(event) => setFilters({ q: event.target.value })}
          leadingIcon={<Search className="size-4" aria-hidden="true" />} />
      </div>
      <div className="w-[150px] min-w-0 lg:w-[200px]">
        <Select sizeVariant="small" aria-label="Runner" value={filters.runner}
          onChange={(event) => setFilters({ runner: event.target.value })}>
          <option value="">All runners</option>
          {runners.map((runner) => <option key={runner} value={runner}>{runner}</option>)}
          <option value="daemon">daemon</option>
        </Select>
      </div>
      <div className="w-[130px] min-w-0 lg:w-40">
        <Select sizeVariant="small" aria-label="Level" value={filters.level}
          onChange={(event) => setFilters({ level: event.target.value as RunnerEventFilters['level'] })}>
          {LEVEL_OPTIONS.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
        </Select>
      </div>
    </>
  );
}

export function RunnerLogToolbar(props: RunnerLogToolbarProps) {
  const title = <h2 id={props.titleId} className="heading-14 whitespace-nowrap">Runner log</h2>;
  const screenLabel = props.fullScreen ? 'Exit full screen' : 'Full screen';
  return (
    <div className="flex min-h-12 shrink-0 flex-wrap items-center justify-end gap-2 border-b px-4 py-[7px]">
      <div className="mr-auto flex items-center gap-4">
        {props.fullScreen ? <DialogTitle asChild>{title}</DialogTitle> : title}
        {props.live && <span className="label-13 inline-flex items-center gap-2 text-gray-900"><Dot />Live</span>}
        <span className="label-13 text-gray-900">{zoneLabel(props.timeMode)}</span>
      </div>
      <RunnerLogFilters {...props} />
      <div className="flex gap-2">
        <ReloadButton onReload={props.reload} disabled={props.loading} />
        <IconButton label="Copy" icon={props.copied ? Check : Copy} onClick={props.copy} disabled={props.copyDisabled} />
        <IconButton ref={props.screenButton} label={screenLabel} icon={props.fullScreen ? Minimize2 : Maximize2}
          onClick={props.toggleFullScreen} />
      </div>
    </div>
  );
}
