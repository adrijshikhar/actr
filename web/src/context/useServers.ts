import * as React from 'react';
import { fetchName, type NameInfo } from '@/lib/api';
import { chosenServer } from '@/lib/server';
import { fetchLocalName, fetchServers, type SavedServer } from '@/lib/servers-api';

export interface ServersState {
  chosen: string;
  label: string;
  saved: SavedServer[];
  others: boolean;
  local: NameInfo | null;
  /** The chosen server. */
  info: NameInfo | null;
  /** The first questions have an answer or failed. */
  asked: boolean;
  reload(): Promise<void>;
}

export function useServers(): ServersState {
  const chosen = chosenServer();
  const [saved, setSaved] = React.useState<SavedServer[]>([]);
  const [local, setLocal] = React.useState<NameInfo | null>(null);
  const [remote, setRemote] = React.useState<NameInfo | null>(null);
  const [asked, setAsked] = React.useState(false);
  const newest = React.useRef(0);

  // Each answer shows as it comes: another server may take long. A failure keeps what was there.
  const reload = React.useCallback(async () => {
    const asked = ++newest.current;
    const keep = <T,>(set: (value: T) => void) => (value: T) => {
      if (asked === newest.current) set(value);
    };
    await Promise.allSettled([
      fetchServers().then(keep(setSaved)),
      fetchLocalName().then(keep(setLocal)),
      chosen ? fetchName().then(keep(setRemote)) : null,
    ]);
    keep(setAsked)(true);
  }, [chosen]);

  React.useEffect(() => { void reload(); }, [reload]);

  const name = chosen || (local?.own_name ? local.name : '');
  React.useEffect(() => { document.title = name ? `${name} · actr` : 'actr'; }, [name]);

  return {
    chosen, label: name || 'host', saved, others: saved.length > 0,
    local, info: chosen ? remote : local, asked, reload,
  };
}

/** 'unknown' until the role is there, so that an observer never asks for the secrets. */
export function secretsAccess(servers: ServersState | undefined): 'yes' | 'no' | 'unknown' {
  if (!servers) return 'yes';
  if (servers.info) return servers.info.role === 'observer' ? 'no' : 'yes';
  return servers.asked ? 'yes' : 'unknown';
}
