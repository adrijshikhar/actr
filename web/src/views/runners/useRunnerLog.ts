import * as React from 'react';
import type { RunnerEventFilters } from './runnerEventsApi';
import { INITIAL_RUNNER_LOG, RunnerLogSession } from './runnerLogSession';

export function useRunnerLog(filters: RunnerEventFilters, visible: boolean) {
  const [query, setQuery] = React.useState(filters.q);
  const [version, reload] = React.useReducer((n: number) => n + 1, 0);
  const [state, setState] = React.useState(INITIAL_RUNNER_LOG);
  const latestState = React.useRef(state);
  const session = React.useRef<RunnerLogSession | null>(null);
  const onScreen = React.useRef(visible);
  const { runner, level, q } = filters;

  React.useEffect(() => {
    const timeout = setTimeout(() => setQuery(q), 250);
    return () => clearTimeout(timeout);
  }, [q]);

  React.useEffect(() => {
    if (q !== query) return;
    const active = new RunnerLogSession({ q, runner, level }, latestState.current, (next) => {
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
  }, [q, query, runner, level, version]);

  React.useEffect(() => {
    onScreen.current = visible;
    session.current?.setVisible(visible);
  }, [visible]);

  return { state: q === query ? state : { ...state, loading: true, connected: false }, session, reload };
}
