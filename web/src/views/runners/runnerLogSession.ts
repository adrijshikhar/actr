import { fetchRunnerEvents, openRunnerEventStream, type RunnerEvent, type RunnerEventFilters } from './runnerEventsApi';
import { FIRST_PAGE_SIZE, mergeLogRows, PAGE_SIZE, type LogDirection, type RunnerLogRows } from './runnerLogBuffer';

export interface RunnerLogState extends RunnerLogRows {
  loading: boolean;
  failed: boolean;
  connected: boolean;
  reset: number;
  newCount: number;
  allRunners: boolean;
}

export const INITIAL_RUNNER_LOG: RunnerLogState = {
  entries: [],
  hasOlder: false,
  hasNewer: false,
  loading: true,
  failed: false,
  connected: false,
  reset: 0,
  newCount: 0,
  allRunners: true,
};

export class RunnerLogSession {
  private state: RunnerLogState;
  private readonly lifetime = new AbortController();
  private readonly pages: Partial<Record<LogDirection, AbortController>> = {};
  private recovery?: AbortController;
  private stream?: () => void;
  private retry?: ReturnType<typeof setTimeout>;
  private retryDelay = 1000;
  private visible = false;
  private following = true;
  private direction: LogDirection = 'older';
  private ready = false;
  private opened = false;
  private latestId = 0;
  private cursor = 0;

  constructor(
    private readonly filters: RunnerEventFilters,
    previous: RunnerLogState,
    private readonly publish: (state: RunnerLogState) => void
  ) {
    this.state = { ...previous, loading: true, failed: false, newCount: 0, connected: false };
  }

  private update(changes: Partial<RunnerLogState>) {
    this.state = { ...this.state, ...changes };
    this.publish(this.state);
  }

  async start() {
    const signal = this.lifetime.signal;
    this.publish(this.state);
    try {
      const page = await fetchRunnerEvents(this.filters, { limit: FIRST_PAGE_SIZE }, signal);
      if (signal.aborted) return;
      this.cursor = page.cursor;
      this.latestId = page.events.at(-1)?.id ?? 0;
      this.following = true;
      this.ready = true;
      this.update({
        entries: page.events,
        hasOlder: page.has_more,
        hasNewer: false,
        loading: false,
        reset: this.state.reset + 1,
        allRunners: !this.filters.runner,
      });
      this.connect();
    } catch {
      if (!signal.aborted) this.update({ failed: true, loading: false });
    }
  }

  async loadPage(direction: LogDirection) {
    if (this.state.loading || this.state.failed || this.pages[direction] || this.lifetime.signal.aborted) return;
    const older = direction === 'older';
    const edge = (older ? this.state.entries[0] : this.state.entries.at(-1))?.id;
    if (!edge || (older ? !this.state.hasOlder : !this.state.hasNewer || this.recovery)) return;
    const controller = new AbortController();
    this.pages[direction] = controller;
    const { signal } = controller;
    try {
      const page = await fetchRunnerEvents(this.filters, {
        limit: PAGE_SIZE,
        ...(older ? { before: edge } : { after: edge }),
      }, signal);
      if (signal.aborted) return;
      const currentEdge = (older ? this.state.entries[0] : this.state.entries.at(-1))?.id;
      if (currentEdge === undefined || (older ? currentEdge > edge : currentEdge < edge)) return;
      const rows = older
        ? { ...this.state, hasOlder: page.has_more }
        : { ...this.state, hasNewer: page.has_more || (page.events.at(-1)?.id ?? edge) < this.latestId };
      this.update(mergeLogRows(rows, page.events, direction, this.direction === 'older'));
    } catch {
      if (!signal.aborted) this.update({ failed: true });
    } finally {
      if (this.pages[direction] === controller) delete this.pages[direction];
    }
  }

  setViewport(following: boolean, direction: LogDirection) {
    this.following = following;
    this.direction = direction;
    if (following && this.state.newCount) this.update({ newCount: 0 });
  }

  setVisible(visible: boolean) {
    if (this.visible === visible) return;
    this.visible = visible;
    if (visible) void this.resumeStream();
    else this.pauseStream();
  }

  stop() {
    this.lifetime.abort();
    this.pauseStream();
    this.pages.older?.abort();
    this.pages.newer?.abort();
  }

  private pauseStream() {
    this.stream?.();
    this.stream = undefined;
    this.recovery?.abort();
    this.recovery = undefined;
    clearTimeout(this.retry);
    this.retry = undefined;
    if (this.state.connected && !this.lifetime.signal.aborted) this.update({ connected: false });
  }

  private receive(entries: RunnerEvent[]) {
    if (!entries.length) return;
    const previousLatest = this.latestId;
    const newEntries = entries.filter((event) => event.id > previousLatest);
    this.latestId = Math.max(previousLatest, entries.at(-1)!.id);
    const keepOlder = !this.following;
    const append = !this.state.hasNewer;
    const visibleRows = append
      ? entries.filter((event) => event.id > previousLatest || this.state.entries.some((row) => row.id === event.id))
      : entries.filter((event) => this.state.entries.some((row) => row.id === event.id));
    const rows = mergeLogRows(this.state, visibleRows, 'newer', keepOlder);
    this.update({
      ...rows,
      newCount: this.state.newCount + (keepOlder ? newEntries.length : 0),
    });
  }

  private connect() {
    if (!this.visible || !this.ready || this.stream || this.lifetime.signal.aborted) return;
    try {
      this.stream = openRunnerEventStream(this.filters, this.cursor, {
        open: () => {
          this.opened = true;
          this.retryDelay = 1000;
          this.update({ connected: true });
        },
        error: () => this.scheduleRetry(),
        event: (entry, cursor) => {
          this.receive([entry]);
          if (Number.isSafeInteger(cursor)) this.cursor = Math.max(this.cursor, cursor);
        },
      });
    } catch {
      this.scheduleRetry();
    }
  }

  private scheduleRetry() {
    this.pauseStream();
    if (!this.visible || this.lifetime.signal.aborted) return;
    this.retry = setTimeout(() => {
      this.retry = undefined;
      void this.resumeStream();
    }, this.retryDelay);
    this.retryDelay = Math.min(this.retryDelay * 2, 8000);
  }

  private async resumeStream() {
    if (!this.visible || this.stream || this.retry || this.recovery || this.lifetime.signal.aborted) return;
    if (!this.opened || !this.latestId) {
      this.connect();
      return;
    }
    this.pages.newer?.abort();
    delete this.pages.newer;
    const controller = new AbortController();
    this.recovery = controller;
    const { signal } = controller;
    try {
      let hasMore = true;
      while (hasMore && !signal.aborted) {
        const page = await fetchRunnerEvents(this.filters, { after: this.latestId, limit: 500 }, signal);
        if (signal.aborted) return;
        this.receive(page.events);
        hasMore = page.has_more && page.events.length > 0;
      }
      this.recovery = undefined;
      // Keep the stream cursor so replay also catches repeats of older entries.
      this.connect();
    } catch {
      if (!signal.aborted) this.scheduleRetry();
    }
  }
}
