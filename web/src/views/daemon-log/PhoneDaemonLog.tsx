import { ArrowLeft } from 'lucide-react';
import { BottomBar } from '@/components/shell/BottomBar';
import { IconButton, ReloadButton } from '@/components/ui/button';
import { DialogTitle } from '@/components/ui/dialog';
import { useAppContext } from '@/context/AppContext';
import { LogBody } from '../runners/LogBody';
import { zoneLine } from '../runners/logFormat';
import { PhoneLogTools } from '../runners/PhoneLogTools';
import { phoneDaemonRow } from './daemonRows';
import { DAEMON_TEXTS, useDaemonLogPanel } from './useDaemonLogPanel';

export function PhoneDaemonLog({ titleId, onClose }: { titleId: string; onClose: () => void }) {
  const panel = useDaemonLogPanel();
  const { closeSettings } = useAppContext();
  const { log, filters, changeFilters } = panel;
  const { entries, loading, hasOlder } = log.state;
  const count = `${entries.length}${hasOlder ? '+' : ''} ${entries.length === 1 ? 'line' : 'lines'}`;
  return (
    <>
      <div className="flex h-14 shrink-0 items-center border-b bg-background-200 px-1">
        <IconButton label="Back" icon={ArrowLeft} variant="tertiary" size="phone" onClick={onClose} />
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <DialogTitle id={titleId} className="heading-14 truncate">Daemon log</DialogTitle>
          <p className="label-12 truncate text-gray-900">{zoneLine(panel.timeMode)}</p>
        </div>
        <ReloadButton variant="tertiary" size="phone" disabled={loading} onReload={log.reload} />
      </div>
      <PhoneLogTools placeholder="Search lines" search={filters.q} onSearch={(q) => changeFilters({ q })}
        level={filters.level} onLevel={(level) => changeFilters({ level })} title="Filter lines"
        showLabel={loading ? 'Show lines' : `Show ${count}`} onClear={() => changeFilters({ level: '' })} />
      <div className="flex min-h-0 flex-1 flex-col border-t">
        <LogBody log={log} node={panel.node} setNode={panel.setNode} texts={DAEMON_TEXTS} labelledBy={titleId} phone
          renderRow={(entry) => phoneDaemonRow(entry, panel.timeMode, panel.dated)} filtered={panel.filtered}
          onClearFilters={panel.clearFilters} />
      </div>
      {/* A tap on a section leaves the log and Settings, which is still open under it. */}
      <div onClick={(event) => {
        if (!(event.target as Element).closest('button')) return;
        onClose();
        closeSettings();
      }}>
        <BottomBar />
      </div>
    </>
  );
}
