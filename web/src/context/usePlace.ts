import * as React from 'react';
import type { NavTab } from './AppContext';

const PATHS: Record<Exclude<NavTab, 'run-detail'>, string> = {
  dashboard: '/',
  vitals: '/vitals',
  runners: '/runners',
  'runner-log': '/runners/log',
  history: '/history',
  secrets: '/secrets',
};

interface Place {
  tab: NavTab;
  runId: string | null;
}

function readPlace(): Place {
  const path = window.location.pathname.replace(/\/+$/, '') || '/';
  const run = /^\/runs\/([^/]+)$/.exec(path);
  if (run) {
    try {
      return { tab: 'run-detail', runId: decodeURIComponent(run[1]) };
    } catch {
      return { tab: 'dashboard', runId: null }; // a mistyped % in the address
    }
  }
  const known = Object.entries(PATHS).find(([, value]) => value === path);
  return { tab: (known?.[0] ?? 'dashboard') as NavTab, runId: null };
}

/** The open page, kept in the address: back, forward, reload and bookmarks work. */
export function usePlace(onBrowserMove: () => void) {
  const [place, setPlace] = React.useState(readPlace);

  React.useEffect(() => {
    const onPopState = () => {
      setPlace(readPlace());
      onBrowserMove();
    };
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, [onBrowserMove]);

  const go = React.useCallback((path: string) => {
    if (path !== window.location.pathname) window.history.pushState(null, '', path);
    setPlace(readPlace());
  }, []);
  const setActiveTab = React.useCallback((tab: NavTab) => go(tab === 'run-detail' ? PATHS.history : PATHS[tab]), [go]);
  const openRunDetail = React.useCallback((runId: string) => go(`/runs/${encodeURIComponent(runId)}`), [go]);

  return { activeTab: place.tab, activeRunId: place.runId, setActiveTab, openRunDetail };
}
