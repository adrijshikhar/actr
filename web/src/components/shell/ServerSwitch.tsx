import * as React from 'react';
import { DropdownMenu } from 'radix-ui';
import { Check } from '@/components/animate-ui/icons/check';
import { ChevronDown } from '@/components/animate-ui/icons/chevron-down';
import { Settings } from '@/components/animate-ui/icons/settings';
import { AdminOnly, useLocalRole } from '@/components/ui/admin-only';
import { Skeleton } from '@/components/ui/controls';
import { TooltipContent, TooltipRoot, TooltipTrigger } from '@/components/ui/tooltip';
import { useAppContext } from '@/context/AppContext';
import { ApiError } from '@/lib/api';
import { formatAppVersion } from '@/lib/format';
import { chooseServer } from '@/lib/server';
import { fetchServerName } from '@/lib/servers-api';
import { cn } from '@/lib/utils';

/** Runner version per server ('' is this machine), asked once while the caller is mounted: the open list. */
export function useVersions(names: string[]): Partial<Record<string, string>> {
  const [versions, setVersions] = React.useState<Partial<Record<string, string>>>({});
  const list = JSON.stringify(names);
  const answered = React.useRef(new Set<string>());
  React.useEffect(() => {
    let closed = false;
    const stops = (JSON.parse(list) as string[]).filter((name) => !answered.current.has(name)).map((name) => {
      const abort = new AbortController();
      const timer = setTimeout(() => abort.abort(), 5000);
      const show = (version: string) => {
        clearTimeout(timer);
        if (closed) return;
        answered.current.add(name);
        setVersions((old) => ({ ...old, [name]: version }));
      };
      // catch after then: an answer that cannot be read is 'No answer' too.
      fetchServerName(name, abort.signal)
        .then((info) => show(formatAppVersion(info.runner_version).display))
        .catch((err) => {
          const code = err instanceof ApiError ? err.code : undefined;
          show(code === 'wrong_key' ? 'Wrong key' : code === 'too_old' ? 'Too old' : 'No answer');
        });
      return () => { clearTimeout(timer); abort.abort(); };
    });
    return () => {
      closed = true;
      stops.forEach((stop) => stop());
    };
  }, [list]);
  return versions;
}

/** The version and the place of the check mark, at the right end of a row. */
export function ServerRowEnd({ version, check, size = 16 }: { version?: string; check?: boolean; size?: 16 | 20 }) {
  return (
    <span className="flex shrink-0 items-center gap-2">
      <span className="label-12-mono flex min-w-12 justify-end whitespace-nowrap text-gray-900">
        {version ?? <Skeleton className="h-3 w-12" />}
      </span>
      <span className={cn('flex justify-center text-gray-1000', size === 20 ? 'w-5' : 'w-4')}>
        {check && <Check size={size} strokeWidth={36 / size} aria-hidden="true" />}
      </span>
    </span>
  );
}

const ITEM = 'flex shrink-0 cursor-pointer items-center gap-3 rounded-lg px-3 focus-visible:-outline-offset-2 data-highlighted:bg-gray-100';
const LINE = <DropdownMenu.Separator className="-mx-1 my-1 h-px shrink-0 bg-gray-400" />;

interface MenuProps {
  chosenRef: React.Ref<HTMLDivElement>;
  onManage: () => void;
}

function ServerMenu({ chosenRef, onManage }: MenuProps) {
  const { servers } = useAppContext();
  const { chosen, saved, local } = servers;
  const admin = useLocalRole() === 'admin';
  const names = ['', ...saved.map((s) => s.name)];
  const versions = useVersions(names);
  return (
    <>
      <DropdownMenu.RadioGroup value={chosen} onValueChange={chooseServer} className="min-h-0 overflow-y-auto">
        {names.map((name) => (
          <DropdownMenu.RadioItem key={name} value={name} ref={name === chosen ? chosenRef : undefined}
            className={cn(ITEM, name ? 'h-10' : 'h-13', name === chosen && 'bg-gray-200 data-highlighted:bg-gray-200')}>
            <span className="flex min-w-0 flex-1 flex-col gap-0.5">
              <span className="label-14 truncate font-medium text-gray-1000" title={name || 'host'}>{name || 'host'}</span>
              {!name && <span className="label-13 truncate text-gray-900">Runs this dashboard</span>}
            </span>
            <ServerRowEnd version={versions[name]} check={name === chosen} />
          </DropdownMenu.RadioItem>
        ))}
      </DropdownMenu.RadioGroup>
      {LINE}
      <AdminOnly allowed={admin}>
        <DropdownMenu.Item className={cn(ITEM, 'h-10')} onSelect={onManage}>
          <Settings size={16} strokeWidth={2.25} className="shrink-0 text-gray-900" aria-hidden="true" />
          <span className="label-14 min-w-0 flex-1 truncate text-gray-1000">Manage servers</span>
        </DropdownMenu.Item>
      </AdminOnly>
      {LINE}
      <DropdownMenu.Label className="flex h-9 shrink-0 items-center gap-3 px-3">
        <span className="label-13 min-w-0 flex-1 truncate text-gray-900">This dashboard</span>
        <ServerRowEnd version={local ? formatAppVersion(local.web_version).display : '--'} />
      </DropdownMenu.Label>
    </>
  );
}

export function ServerSwitch() {
  const { servers, openSettings } = useAppContext();
  const [open, setOpen] = React.useState(false);
  const trigger = React.useRef<HTMLButtonElement>(null);
  const byKeyboard = React.useRef(false);
  const manage = React.useRef(false);
  // The menu focuses its first row after it mounts, so the chosen one takes the focus one tick later.
  const chosenRef = React.useCallback((row: HTMLDivElement | null) => {
    if (row && byKeyboard.current) setTimeout(() => row.focus());
  }, []);

  return (
    <DropdownMenu.Root open={open} onOpenChange={setOpen}>
      <TooltipRoot>
        <TooltipTrigger asChild>
          <DropdownMenu.Trigger asChild>
            <button
              ref={trigger}
              type="button"
              aria-label={`Server: ${servers.label}`}
              onPointerDown={() => { byKeyboard.current = false; }}
              onKeyDown={() => { byKeyboard.current = true; }}
              className="ml-auto flex h-8 min-w-0 max-w-[145px] cursor-pointer items-center gap-2 rounded-md px-2 text-gray-900 hover:bg-gray-100 aria-expanded:bg-gray-200 aria-expanded:text-gray-1000"
            >
              <span className="label-14 truncate font-medium text-gray-1000">{servers.label}</span>
              <ChevronDown size={16} strokeWidth={2.25} className="shrink-0" aria-hidden="true" />
            </button>
          </DropdownMenu.Trigger>
        </TooltipTrigger>
        {!open && <TooltipContent side="bottom">{servers.label}</TooltipContent>}
      </TooltipRoot>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          align="start"
          sideOffset={4}
          collisionPadding={8}
          className="z-70 flex max-h-(--radix-dropdown-menu-content-available-height) w-max min-w-66 max-w-96 flex-col overflow-hidden rounded-xl border border-gray-500 bg-background-100 p-1"
          // Settings opens after the focus is back on the switch, so that closing it returns there.
          onCloseAutoFocus={(e) => {
            if (!manage.current) return;
            manage.current = false;
            e.preventDefault();
            trigger.current?.focus();
            openSettings('servers');
          }}
        >
          <ServerMenu chosenRef={chosenRef} onManage={() => { manage.current = true; }} />
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}
