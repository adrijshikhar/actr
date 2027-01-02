import { Check, Copy, Search, X } from 'lucide-react';
import { IconButton, ReloadButton } from '@/components/ui/button';
import { Dot } from '@/components/ui/controls';
import { DialogTitle } from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
import { Select } from '@/components/ui/select';
import { LogBody } from '../runners/LogBody';
import { LEVEL_OPTIONS, zoneLabel } from '../runners/logFormat';
import type { DaemonLogFilters } from './daemonLogApi';
import { daemonEntriesAsText, daemonRow } from './daemonRows';
import { DAEMON_TEXTS, useDaemonLogPanel } from './useDaemonLogPanel';

type Panel = ReturnType<typeof useDaemonLogPanel>;

function State({ stopped, live }: Pick<Panel, 'stopped' | 'live'>) {
  if (!stopped && !live) return null;
  return (
    <span className="label-13 inline-flex items-center gap-2 text-gray-900">
      <Dot tone={stopped ? 'red' : 'green'} />{stopped ? 'Daemon stopped' : 'Live'}
    </span>
  );
}

function Head({ panel, titleId, onClose }: { panel: Panel; titleId: string; onClose: () => void }) {
  const { filters, changeFilters, clipboard, log } = panel;
  const { entries, loading } = log.state;
  return (
    <div className="flex min-h-14 shrink-0 flex-wrap items-center justify-end gap-2 border-b px-4 py-[11px]">
      <div className="mr-auto flex items-center gap-4">
        <DialogTitle id={titleId} className="heading-16">Daemon log</DialogTitle>
        <State stopped={panel.stopped} live={panel.live} />
        <span className="label-13 text-gray-900">{zoneLabel(panel.timeMode)}</span>
      </div>
      <div className="w-[280px] min-w-0">
        <Input type="search" sizeVariant="small" aria-label="Search lines" placeholder="Search lines" value={filters.q}
          onChange={(event) => changeFilters({ q: event.target.value })}
          leadingIcon={<Search className="size-4" aria-hidden="true" />} />
      </div>
      <div className="w-40">
        <Select sizeVariant="small" aria-label="Level" value={filters.level}
          onChange={(event) => changeFilters({ level: event.target.value as DaemonLogFilters['level'] })}>
          {LEVEL_OPTIONS.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
        </Select>
      </div>
      <ReloadButton onReload={log.reload} disabled={loading} />
      <IconButton label="Copy" icon={clipboard.copied ? Check : Copy} disabled={!entries.length}
        onClick={() => void clipboard.copy(daemonEntriesAsText(entries, panel.timeMode))} />
      <IconButton label="Close" icon={X} variant="tertiary" onClick={onClose} />
    </div>
  );
}

export function DesktopDaemonLog({ titleId, onClose }: { titleId: string; onClose: () => void }) {
  const panel = useDaemonLogPanel();
  return (
    <>
      <Head panel={panel} titleId={titleId} onClose={onClose} />
      <LogBody log={panel.log} node={panel.node} setNode={panel.setNode} texts={DAEMON_TEXTS} labelledBy={titleId} phone={false}
        renderRow={(entry) => daemonRow(entry, panel.timeMode, panel.dated)} filtered={panel.filtered}
        onClearFilters={panel.clearFilters} copyMessage={panel.clipboard.message} />
    </>
  );
}
