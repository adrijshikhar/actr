import * as React from 'react';
import { Copy, Maximize, Minimize, Search } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { Tooltip } from '@/components/ui/tooltip';
import type { RunnerEventFilters } from './runnerEventsApi';

interface RunnerLogToolbarProps {
  titleId: string;
  runners: string[];
  filters: RunnerEventFilters;
  setFilters: (filters: RunnerEventFilters) => void;
  live: boolean;
  fullScreen: boolean;
  toggleFullScreen: () => void;
  screenButton: React.Ref<HTMLButtonElement>;
  copy: () => void;
  copyDisabled: boolean;
}

export function RunnerLogToolbar(props: RunnerLogToolbarProps) {
  const title = <h2 id={props.titleId} className="whitespace-nowrap text-[15px] font-semibold leading-[22px] text-actr-heading">Runner log</h2>;
  const filters = props.filters;
  return (
    <div className="grid shrink-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-2 border-b border-actr-border px-3 py-2 lg:flex lg:min-h-12">
      <div className="flex items-center gap-2 lg:mr-auto">
        {props.fullScreen ? <DialogTitle asChild>{title}</DialogTitle> : title}
        {props.live && (
          <span className="inline-flex items-center gap-1.5 text-[12px] text-actr-muted-text">
            <span className="size-1.5 rounded-full bg-actr-ok-solid" aria-hidden="true" />Live
          </span>
        )}
      </div>
      <div className="col-span-2 row-start-2 grid min-w-0 gap-2 md:grid-cols-3 lg:flex">
        <div className="min-w-0 lg:w-[160px] xl:w-[220px]">
          <Input type="search" aria-label="Search entries" placeholder="Search entries" value={filters.q}
            onChange={(event) => props.setFilters({ ...filters, q: event.target.value })}
            leadingIcon={<Search className="size-3.5" aria-hidden="true" />} className="h-11 md:h-8" />
        </div>
        <div className="min-w-0 lg:w-[140px] xl:w-[184px]">
          <Select aria-label="Runner" value={filters.runner}
            onChange={(event) => props.setFilters({ ...filters, runner: event.target.value })} className="h-11 md:h-8">
            <option value="">All runners</option>
            {props.runners.map((runner) => <option key={runner} value={runner}>{runner}</option>)}
            <option value="daemon">daemon</option>
          </Select>
        </div>
        <div className="min-w-0 lg:w-[156px] xl:w-[184px]">
          <Select aria-label="Level" value={filters.level}
            onChange={(event) => props.setFilters({ ...filters, level: event.target.value as RunnerEventFilters['level'] })}
            className="h-11 md:h-8">
            <option value="">All entries</option>
            <option value="warning">Warnings and errors</option>
            <option value="error">Errors</option>
          </Select>
        </div>
      </div>
      <RunnerLogActions {...props} />
    </div>
  );
}

function RunnerLogActions({ fullScreen, toggleFullScreen, screenButton, copy, copyDisabled }: RunnerLogToolbarProps) {
  const screenLabel = fullScreen ? 'Exit full screen' : 'Full screen';
  const Icon = fullScreen ? Minimize : Maximize;
  const iconSize = 'h-11 w-11 md:h-8 md:w-8';
  return (
    <div className="col-start-2 row-start-1 flex items-center gap-2">
      <Tooltip content="Copy runner log">
        <Button variant="ghost" size="icon" className={iconSize} aria-label="Copy runner log" onClick={copy} disabled={copyDisabled}>
          <Copy className="size-3.5" aria-hidden="true" />
        </Button>
      </Tooltip>
      <Tooltip content={screenLabel}>
        <Button ref={screenButton} variant="ghost" size="icon" className={iconSize} aria-label={screenLabel} onClick={toggleFullScreen}>
          <Icon className="size-3.5" aria-hidden="true" />
        </Button>
      </Tooltip>
    </div>
  );
}
