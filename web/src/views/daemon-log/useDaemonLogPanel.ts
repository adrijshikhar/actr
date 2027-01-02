import * as React from 'react';
import { useAppContext } from '@/context/AppContext';
import type { LogTexts } from '../runners/LogBody';
import { needsDate, useCopy } from '../runners/logFormat';
import { isDaemonStopped } from '../runners/useOptionalAppContext';
import { useLog } from '../runners/useLog';
import { useLogOnScreen } from '../runners/useLogViewport';
import { EMPTY_DAEMON_FILTERS, type DaemonLogFilters } from './daemonLogApi';
import { DAEMON_SOURCE } from './daemonSource';

export const DAEMON_TEXTS: LogTexts = {
  failed: 'The daemon log could not be loaded.',
  one: 'line',
  many: 'lines',
  emptyTitle: 'No lines yet',
  emptyText: 'Lines appear when the daemon writes to its log.',
};

/** What the desktop and the phone form of the daemon log share. */
export function useDaemonLogPanel() {
  const context = useAppContext();
  const [filters, setFilters] = React.useState(EMPTY_DAEMON_FILTERS);
  const [node, setNode] = React.useState<HTMLDivElement | null>(null);
  const onScreen = useLogOnScreen(node);
  const log = useLog(DAEMON_SOURCE, filters, onScreen);
  const clipboard = useCopy('Daemon log');
  const stopped = isDaemonStopped(context);

  function changeFilters(next: Partial<DaemonLogFilters>) {
    clipboard.clear();
    setFilters((current) => ({ ...current, ...next }));
  }
  return {
    log, node, setNode, filters, changeFilters, clipboard, stopped,
    live: !stopped && log.state.connected,
    timeMode: context.logTimes,
    dated: needsDate(log.state.entries[0]?.time, context.logTimes),
    filtered: Object.values(filters).some(Boolean),
    clearFilters: () => changeFilters(EMPTY_DAEMON_FILTERS),
  };
}
