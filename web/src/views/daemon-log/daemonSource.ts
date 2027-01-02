import type { LogSource } from '../runners/logSession';
import { fetchDaemonLog, openDaemonLogStream, type DaemonEntry, type DaemonLogFilters } from './daemonLogApi';

export const DAEMON_SOURCE: LogSource<DaemonEntry, DaemonLogFilters> = {
  fetchPage: (filters, page, signal) => fetchDaemonLog(filters, page, signal),
  openStream: (filters, cursor, handlers) => openDaemonLogStream(filters, cursor, handlers),
  endRows: 0,
};
