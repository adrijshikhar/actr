import * as React from 'react';
import { chosenServer, serverHref } from '@/lib/server';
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

const currentPath = () => window.location.pathname.replace(/\/+$/, '') || '/';
const pathOf = (tab: NavTab) => (tab === 'run-detail' ? PATHS.history : PATHS[tab]);
const hrefOf = (path: string) => path + serverHref(chosenServer()).slice(1); // keeps ?server=

function readPlace(): Place {
  const path = currentPath();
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
    const from = currentPath();
    if (path !== from) window.history.pushState({ from }, '', hrefOf(path));
    setPlace(readPlace());
  }, []);
  const setActiveTab = React.useCallback((tab: NavTab) => go(pathOf(tab)), [go]);
  const openRunDetail = React.useCallback((runId: string) => go(`/runs/${encodeURIComponent(runId)}`), [go]);
  /** The back arrow of a page. It adds no step, or the browser's own back would reopen the page that was just left. */
  const goBackTo = React.useCallback((tab: NavTab) => {
    if (window.history.state?.from === pathOf(tab)) {
      window.history.back();
      return;
    }
    window.history.replaceState(window.history.state, '', hrefOf(pathOf(tab)));
    setPlace(readPlace());
  }, []);

  return { activeTab: place.tab, activeRunId: place.runId, setActiveTab, openRunDetail, goBackTo };
}
