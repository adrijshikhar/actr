import type { LogSource } from './logSession';
import { fetchRunnerEvents, openRunnerEventStream, type RunnerEvent, type RunnerEventFilters } from './runnerEventsApi';

export const RUNNER_SOURCE: LogSource<RunnerEvent, RunnerEventFilters> = {
  fetchPage: (filters, page, signal) => fetchRunnerEvents(filters, page, signal),
  openStream: (filters, cursor, handlers) => openRunnerEventStream(filters, cursor, handlers),
  // The end notice takes one row.
  endRows: 1,
};
