import * as React from 'react';
import { AnimateIcon } from '@animate-ui/react/icons';
import { ChevronRight } from '@/components/animate-ui/icons/chevron-right';
import { LoaderCircle } from '@/components/animate-ui/icons/loader-circle';
import { Plus } from '@/components/animate-ui/icons/plus';
import { Button } from '@/components/ui/button';
import { CommandBox, Dot, Skeleton } from '@/components/ui/controls';
import { Note } from '@/components/ui/note';
import { ApiError } from '@/lib/api';
import { fetchServerName, fetchServers, type ChangedServer, type SavedServer } from '@/lib/servers-api';
import { AddServerDialog, EditServerDialog, RemoveServerDialog } from './ServerDialogs';
import { useOptionalAppContext } from './useOptionalAppContext';

type State = 'Checking…' | 'Connected' | 'No answer' | 'Wrong key';

function ServerState({ name }: { name: string }) {
  const [state, setState] = React.useState<State>('Checking…');
  React.useEffect(() => {
    fetchServerName(name, AbortSignal.timeout(5000)).then(
      () => setState('Connected'),
      (err) => {
        const code = err instanceof ApiError ? err.code : undefined;
        setState(code === 'wrong_key' ? 'Wrong key' : code === 'too_old' ? 'Connected' : 'No answer');
      }
    );
  }, [name]);
  return (
    <span className="label-13 flex shrink-0 items-center gap-1.5 text-gray-900">
      {state === 'Checking…'
        ? <LoaderCircle animate loop size={16} strokeWidth={1.5} aria-hidden="true" />
        : <Dot tone={state === 'Connected' ? 'green' : 'red'} />}
      {state}
    </span>
  );
}

function useSavedServers() {
  const app = useOptionalAppContext();
  const reloadApp = app?.servers?.reload;
  const [saved, setSaved] = React.useState<SavedServer[] | null>(null);
  const [error, setError] = React.useState<unknown>(null);
  // Goes up with every load, so that each server is asked again.
  const [round, setRound] = React.useState(0);
  // Only the newest load counts: an older answer may come last.
  const newest = React.useRef(0);
  const load = React.useCallback(async () => {
    const asked = ++newest.current;
    try {
      const next = await fetchServers();
      if (asked !== newest.current) return;
      setSaved(next);
      setError(null);
      setRound((n) => n + 1);
    } catch (err) {
      if (asked === newest.current) setError(err);
    }
  }, []);
  React.useEffect(() => { void load(); }, [load]);

  /** Shows a change at once, then asks again. */
  const apply = (name: string, next: ChangedServer | null) => {
    setSaved((list) => list?.flatMap((s) => (s.name !== name ? [s] : next ? [{ name: next.name, address: next.address }] : [])) ?? null);
    void load();
    void reloadApp?.();
  };
  return { saved, error, round, load, apply };
}

const HOST = (
  <span className="flex min-w-0 flex-1 flex-col gap-0.5">
    <span className="label-14 truncate font-medium text-gray-1000">host</span>
    <span className="label-13 truncate text-gray-900">Runs this dashboard</span>
  </span>
);

function NameAndAddress({ server }: { server: SavedServer }) {
  return (
    <span className="flex min-w-0 flex-1 flex-col gap-0.5">
      <span className="label-14 truncate font-medium text-gray-1000">{server.name}</span>
      <span className="label-13-mono truncate text-gray-900">{server.address}</span>
    </span>
  );
}

export function SettingsServersSection({ isPhone }: { isPhone: boolean }) {
  const { saved, error, round, load, apply } = useSavedServers();
  const [adding, setAdding] = React.useState(false);
  const [editing, setEditing] = React.useState<string | null>(null);
  const [removing, setRemoving] = React.useState<string | null>(null);
  const root = React.useRef<HTMLDivElement>(null);
  const addButton = React.useRef<HTMLButtonElement>(null);
  // Where the focus goes once the list shows a change: a renamed server, or '' for Add server.
  const focusNext = React.useRef<string | null>(null);

  React.useEffect(() => {
    const target = focusNext.current;
    if (target === null) return;
    focusNext.current = null;
    // After the dialog has given the focus back.
    setTimeout(() => {
      (target ? root.current?.querySelector<HTMLElement>(`[data-server="${target}"] button`) : addButton.current)?.focus();
    });
  }, [saved]);

  const changed = (name: string, next: ChangedServer | null) => {
    if (!next) focusNext.current = '';
    else if (next.name !== name) focusNext.current = next.name;
    apply(name, next);
  };

  if (error instanceof ApiError && error.code === 'login_local') {
    return (
      <div className="flex flex-col items-start gap-3">
        <p className="copy-14 text-gray-900">Run actr web to log in</p>
        <CommandBox command="actr web" size={isPhone ? 'default' : 'small'} className={isPhone ? 'w-full' : 'w-[260px]'} />
      </div>
    );
  }
  if (error && !saved) {
    return (
      <Note tone="red" action={<Button variant="secondary" size={isPhone ? 'large' : 'small'} onClick={() => void load()}>Try again</Button>}>
        Not available right now.
      </Note>
    );
  }
  if (!saved) return <Skeleton className="h-16 w-full shrink-0" />;

  const add = (
    <AnimateIcon animateOnHover asChild>
      <Button ref={addButton} size={isPhone ? 'large' : 'small'} className={isPhone ? 'w-full' : undefined} onClick={() => setAdding(true)}>
        <Plus size={16} strokeWidth={1.5} aria-hidden="true" />
        <span>Add server</span>
      </Button>
    </AnimateIcon>
  );

  return (
    <div ref={root} className="flex flex-col">
      {isPhone ? (
        <>
          <div className="-mx-4 [&>*+*]:border-t">
            <div className="flex h-17 items-center gap-3 px-4">{HOST}</div>
            {saved.map((server) => (
              <div key={server.name} data-server={server.name}>
                <button type="button" onClick={() => setEditing(server.name)} className="flex h-17 w-full cursor-pointer items-center gap-3 px-4 text-left">
                  <NameAndAddress server={server} />
                  <ServerState key={round} name={server.name} />
                  <ChevronRight size={16} strokeWidth={1.5} className="shrink-0 text-gray-900" aria-hidden="true" />
                </button>
              </div>
            ))}
          </div>
          <div className="pt-4">{add}</div>
        </>
      ) : (
        <>
          <div className="mb-3 flex items-center justify-between gap-4">
            <h4 className="heading-14 text-gray-1000">{saved.length + 1} {saved.length ? 'servers' : 'server'}</h4>
            {add}
          </div>
          <div className="[&>*+*]:border-t">
            <div className="flex h-16 items-center gap-3">{HOST}</div>
            {saved.map((server) => (
              <div key={server.name} data-server={server.name} className="flex h-16 items-center gap-3">
                <NameAndAddress server={server} />
                <ServerState key={round} name={server.name} />
                <div className="ml-1 flex shrink-0 gap-2">
                  <Button variant="secondary" size="small" aria-label={`Edit ${server.name}`} onClick={() => setEditing(server.name)}>Edit</Button>
                  <Button variant="secondary" size="small" aria-label={`Remove ${server.name}`} onClick={() => setRemoving(server.name)}>Remove</Button>
                </div>
              </div>
            ))}
          </div>
        </>
      )}
      <AddServerDialog open={adding} isPhone={isPhone} onOpenChange={setAdding} />
      <EditServerDialog name={editing} saved={saved} isPhone={isPhone} onClose={() => setEditing(null)} onChanged={changed} />
      <RemoveServerDialog name={removing} isPhone={isPhone} onClose={() => setRemoving(null)} onRemoved={(name) => changed(name, null)} />
    </div>
  );
}
