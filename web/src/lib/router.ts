import { useState, useEffect, useCallback } from 'react';

export type NavTab = 'dashboard' | 'vitals' | 'runners' | 'history' | 'run-detail' | 'secrets';

export interface HistoryFilters {
  repo?: string;
  status?: string;
  q?: string;
}

export type RunDetailTab = 'logs' | 'metrics';

export interface ParsedRoute {
  tab: NavTab;
  runId: string | null;
  detailTab: RunDetailTab;
  historyFilters: HistoryFilters;
}

export function parseHash(hash: string): ParsedRoute {
  const cleaned = hash.startsWith('#') ? hash.slice(1) : hash;
  const [rawPath, rawQuery = ''] = cleaned.split('?');
  const path = rawPath && rawPath.startsWith('/') ? rawPath : `/${rawPath || ''}`;
  const params = new URLSearchParams(rawQuery);

  if (path === '/vitals') {
    return { tab: 'vitals', runId: null, detailTab: 'logs', historyFilters: {} };
  }
  if (path === '/runners') {
    return { tab: 'runners', runId: null, detailTab: 'logs', historyFilters: {} };
  }
  if (path === '/history') {
    return {
      tab: 'history',
      runId: null,
      detailTab: 'logs',
      historyFilters: {
        repo: params.get('repo') || undefined,
        status: params.get('status') || undefined,
        q: params.get('q') || undefined,
      },
    };
  }
  if (path.startsWith('/runs/')) {
    const rawId = path.slice('/runs/'.length).split('/')[0];
    const runId = rawId ? decodeURIComponent(rawId) : null;
    if (runId) {
      const tabParam = params.get('tab');
      return {
        tab: 'run-detail',
        runId,
        detailTab: tabParam === 'metrics' ? 'metrics' : 'logs',
        historyFilters: {},
      };
    }
  }
  if (path === '/secrets') {
    return { tab: 'secrets', runId: null, detailTab: 'logs', historyFilters: {} };
  }

  return { tab: 'dashboard', runId: null, detailTab: 'logs', historyFilters: {} };
}

export function buildHashUrl(route: {
  tab: NavTab;
  runId?: string | null;
  detailTab?: RunDetailTab;
  historyFilters?: HistoryFilters;
}): string {
  switch (route.tab) {
    case 'vitals':
      return '#/vitals';
    case 'runners':
      return '#/runners';
    case 'history': {
      const params = new URLSearchParams();
      if (route.historyFilters?.repo) params.set('repo', route.historyFilters.repo);
      if (route.historyFilters?.status) params.set('status', route.historyFilters.status);
      if (route.historyFilters?.q) params.set('q', route.historyFilters.q);
      const qs = params.toString();
      return `#/history${qs ? `?${qs}` : ''}`;
    }
    case 'run-detail': {
      if (!route.runId) return '#/history';
      const qs = route.detailTab === 'metrics' ? '?tab=metrics' : '';
      return `#/runs/${encodeURIComponent(route.runId)}${qs}`;
    }
    case 'secrets':
      return '#/secrets';
    case 'dashboard':
    default:
      return '#/';
  }
}

export function navigateTo(hash: string) {
  const target = hash.startsWith('#') ? hash : `#${hash}`;
  if (typeof window !== 'undefined' && window.location.hash !== target) {
    window.location.hash = target;
  }
}

export function useHashRoute() {
  const [route, setRoute] = useState<ParsedRoute>(() =>
    typeof window !== 'undefined' ? parseHash(window.location.hash) : parseHash('#/')
  );

  useEffect(() => {
    const onHashChange = () => {
      setRoute(parseHash(window.location.hash));
    };
    window.addEventListener('hashchange', onHashChange);
    return () => window.removeEventListener('hashchange', onHashChange);
  }, []);

  const navigate = useCallback(
    (
      next:
        | string
        | {
            tab: NavTab;
            runId?: string | null;
            detailTab?: RunDetailTab;
            historyFilters?: HistoryFilters;
          }
    ) => {
      const hash = typeof next === 'string' ? next : buildHashUrl(next);
      navigateTo(hash);
      setRoute(parseHash(hash));
    },
    []
  );

  return { route, navigate };
}
