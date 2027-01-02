import * as React from 'react';
import type { LogEntry } from './logBuffer';
import { initialLog, LogSession, type LogSource } from './logSession';

/** `source` must be a constant. Search waits 250 ms; other filters apply at once. */
export function useLog<E extends LogEntry, F extends { q: string }>(source: LogSource<E, F>, filters: F, visible: boolean) {
  const [query, setQuery] = React.useState(filters.q);
  const [version, reload] = React.useReducer((n: number) => n + 1, 0);
  const [state, setState] = React.useState(() => initialLog(source));
  const latestState = React.useRef(state);
  const session = React.useRef<LogSession<E, F> | null>(null);
  const onScreen = React.useRef(visible);
  const { q } = filters;
  const key = JSON.stringify(filters);

  React.useEffect(() => {
    const timeout = setTimeout(() => setQuery(q), 250);
    return () => clearTimeout(timeout);
  }, [q]);

  React.useEffect(() => {
    if (q !== query) return;
    const active = new LogSession(source, JSON.parse(key) as F, latestState.current, (next) => {
      latestState.current = next;
      setState(next);
    });
    session.current = active;
    active.setVisible(onScreen.current);
    void active.start();
    return () => {
      active.stop();
      session.current = null;
    };
  }, [source, q, query, key, version]);

  React.useEffect(() => {
    onScreen.current = visible;
    session.current?.setVisible(visible);
  }, [visible]);

  return { state: q === query ? state : { ...state, loading: true, connected: false }, session, reload };
}
