import * as React from 'react';
import { ChevronDown } from '@/components/animate-ui/icons/chevron-down';
import { Settings } from '@/components/animate-ui/icons/settings';
import { AdminOnly, useLocalRole } from '@/components/ui/admin-only';
import { Drawer } from '@/components/ui/drawer';
import { useAppContext } from '@/context/AppContext';
import { formatAppVersion } from '@/lib/format';
import { chooseServer } from '@/lib/server';
import { cn } from '@/lib/utils';
import { ServerRowEnd, useVersions } from './ServerSwitch';

const ROW = 'flex shrink-0 items-center gap-3 border-t px-4';
const BUTTON = 'w-full cursor-pointer text-left focus-visible:-outline-offset-2';

function ServerList({ close }: { close: () => void }) {
  const { servers, openSettings } = useAppContext();
  const { chosen, saved, local } = servers;
  const admin = useLocalRole() === 'admin';
  const names = ['', ...saved.map((s) => s.name)];
  const versions = useVersions(names);
  return (
    <div className="-mx-4 -mb-5 flex min-h-0 flex-col">
      <ul className="min-h-0 overflow-y-auto">
        {names.map((name) => (
          <li key={name}>
            <button type="button" aria-current={name === chosen || undefined}
              onClick={() => { close(); chooseServer(name); }}
              className={cn(ROW, BUTTON, 'py-2', name ? 'min-h-13' : 'min-h-17', name === chosen && 'bg-gray-200')}>
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="label-14 line-clamp-2 font-medium text-gray-1000 [overflow-wrap:anywhere]">{name || 'host'}</span>
                {!name && <span className="label-13 truncate text-gray-900">Runs this dashboard</span>}
              </span>
              <ServerRowEnd version={versions[name]} check={name === chosen} size={20} />
            </button>
          </li>
        ))}
      </ul>
      <AdminOnly allowed={admin}>
        {/* Settings opens after the focus is back on the switch, so that closing it returns there. */}
        <button type="button" onClick={() => { close(); setTimeout(() => openSettings('servers')); }} className={cn(ROW, BUTTON, 'h-13')}>
          <Settings size={20} strokeWidth={1.8} className="shrink-0 text-gray-900" aria-hidden="true" />
          <span className="label-14 text-gray-1000">Manage servers</span>
        </button>
      </AdminOnly>
      <div className={cn(ROW, 'h-13')}>
        <span className="label-13 min-w-0 flex-1 truncate text-gray-900">This dashboard</span>
        <ServerRowEnd version={local ? formatAppVersion(local.web_version).display : '--'} size={20} />
      </div>
    </div>
  );
}

export function PhoneServerSwitch() {
  const { servers } = useAppContext();
  const [open, setOpen] = React.useState(false);
  return (
    <>
      <button
        type="button"
        aria-label={`Server: ${servers.label}`}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen(true)}
        className="hit-44 mr-1 flex h-8 max-w-40 shrink-0 cursor-pointer items-center gap-1.5 rounded-md border border-gray-400 bg-background-100 px-[9px] text-gray-900"
      >
        <span className="label-14 truncate font-medium text-gray-1000">{servers.label}</span>
        <ChevronDown size={16} strokeWidth={2.25} className="shrink-0" aria-hidden="true" />
      </button>
      <Drawer open={open} onOpenChange={setOpen} title="Servers">
        <ServerList close={() => setOpen(false)} />
      </Drawer>
    </>
  );
}
