import { FIRST_PAGE_SIZE, mergeLogRows, PAGE_SIZE, type LogDirection, type LogEntry, type LogRows } from './logBuffer';

/** Empty pages with `next` that are followed before the user has to ask. */
const MAX_REQUESTS_IN_A_ROW = 5;

export interface LogPage<E> {
  events: E[];
  has_more: boolean;
  cursor: number;
  next?: number;
  reset?: boolean;
}

export interface LogStreamHandlers<E> {
  open: () => void;
  error: () => void;
  event: (entry: E, cursor: number) => void;
  reset?: () => void;
}

export interface LogSource<E extends LogEntry, F> {
  fetchPage: (filters: F, page: { limit: number; before?: number; after?: number }, signal: AbortSignal) => Promise<LogPage<E>>;
  openStream: (filters: F, cursor: number, handlers: LogStreamHandlers<E>) => () => void;
  endRows: number;
}

export interface LogState<E extends LogEntry> extends LogRows<E> {
  loading: boolean;
  failed: boolean;
  connected: boolean;
  /** The filters that the entries belong to. */
  filterKey?: string;
  reset: number;
  newCount: number;
  /** Entries that just arrived at the bottom; only these fade in. */
  fresh: readonly number[];
}

export function initialLog<E extends LogEntry, F>(source: LogSource<E, F>): LogState<E> {
  return {
    entries: [], hasOlder: false, hasNewer: false, endRows: source.endRows,
    loading: true, failed: false, connected: false, reset: 0, newCount: 0, fresh: [],
  };
}

export class LogSession<E extends LogEntry, F> {
  private state: LogState<E>;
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
    private readonly source: LogSource<E, F>,
    private readonly filters: F,
    previous: LogState<E>,
    private readonly publish: (state: LogState<E>) => void
  ) {
    this.state = { ...previous, connected: false };
  }

  private update(changes: Partial<LogState<E>>) {
    this.state = { ...this.state, ...changes };
    this.publish(this.state);
  }

  async start() {
    const signal = this.lifetime.signal;
    // The old rows stay until the answer is there.
    this.update({ loading: true, failed: false, newCount: 0, fresh: [] });
    try {
      const page = await this.source.fetchPage(this.filters, { limit: FIRST_PAGE_SIZE }, signal);
      if (signal.aborted) return;
      this.cursor = page.cursor;
      this.latestId = page.events.at(-1)?.id ?? 0;
      this.following = true;
      this.ready = true;
      this.update({
        entries: page.events, hasOlder: page.has_more, hasNewer: false,
        olderNext: page.next, newerNext: undefined, stalled: false,
        loading: false, reset: this.state.reset + 1, filterKey: JSON.stringify(this.filters),
      });
      this.connect();
      if (page.next) await this.loadPage('older');
    } catch {
      if (signal.aborted) return;
      const otherFilters = this.state.filterKey !== JSON.stringify(this.filters);
      this.update({
        failed: true, loading: false,
        ...(otherFilters ? { entries: [], hasOlder: false, hasNewer: false, olderNext: undefined, stalled: false } : {}),
      });
    }
  }

  /** The position is stale: load the newest page again. */
  private restart() {
    if (this.state.loading) return;
    this.pauseStream();
    this.abortPages();
    this.ready = false;
    this.opened = false;
    void this.start();
  }

  private abortPages() {
    for (const direction of ['older', 'newer'] as const) {
      this.pages[direction]?.abort();
      delete this.pages[direction];
    }
  }

  private edge(direction: LogDirection) {
    return direction === 'older'
      ? this.state.olderNext ?? this.state.entries[0]?.id
      : this.state.newerNext ?? this.state.entries.at(-1)?.id;
  }

  loadOlder() {
    this.update({ stalled: false });
    return this.loadPage('older');
  }

  async loadPage(direction: LogDirection) {
    const { loading, failed, hasOlder, hasNewer, stalled } = this.state;
    if (loading || failed || this.pages[direction] || this.lifetime.signal.aborted) return;
    if (direction === 'older' ? !hasOlder || stalled : !hasNewer || this.recovery) return;
    if (!this.edge(direction)) return;
    const controller = new AbortController();
    this.pages[direction] = controller;
    try {
      await this.loadChain(direction, controller.signal);
    } catch {
      if (!controller.signal.aborted) this.update({ failed: true });
    } finally {
      if (this.pages[direction] === controller) delete this.pages[direction];
    }
  }

  /** One page, and more while the server answers short with `next`. */
  private async loadChain(direction: LogDirection, signal: AbortSignal) {
    let found = 0;
    for (let request = 1; request <= MAX_REQUESTS_IN_A_ROW; request += 1) {
      const edge = this.edge(direction)!;
      const position = direction === 'older' ? { before: edge } : { after: edge };
      const page = await this.source.fetchPage(this.filters, { limit: PAGE_SIZE, ...position }, signal);
      if (signal.aborted) return;
      if (page.reset) return this.restart();
      if (!this.addPage(direction, edge, page)) return;
      found += page.events.length;
      if (!page.next || !page.has_more || found >= PAGE_SIZE) return;
    }
    if (direction === 'older') this.update({ stalled: true });
  }

  private addPage(direction: LogDirection, edge: number, page: LogPage<E>) {
    const older = direction === 'older';
    const current = this.edge(direction);
    // The buffer dropped this end while the request ran.
    if (current === undefined || (older ? current > edge : current < edge)) return false;
    const end = page.next ?? page.events.at(-1)?.id ?? edge;
    const rows = older
      ? { ...this.state, hasOlder: page.has_more, olderNext: page.next }
      : { ...this.state, hasNewer: page.has_more || end < this.latestId, newerNext: page.next };
    this.update(mergeLogRows(rows, page.events, direction, this.direction === 'older'));
    return true;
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
    this.abortPages();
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

  private receive(entries: E[]) {
    if (!entries.length) return;
    const previousLatest = this.latestId;
    const first = this.state.entries[0]?.id ?? Infinity;
    const known = (event: E) => this.state.entries.some((row) => row.id === event.id);
    // A warning that repeats gets a new revision, so it can arrive after a newer entry.
    const unseen = (event: E) => event.id > previousLatest || (event.id > first && !known(event));
    const newEntries = entries.filter(unseen);
    this.latestId = Math.max(previousLatest, entries.at(-1)!.id);
    const keepOlder = !this.following;
    const visibleRows = this.state.hasNewer
      ? entries.filter(known)
      : entries.filter((event) => unseen(event) || known(event));
    const rows = mergeLogRows(this.state, visibleRows, 'newer', keepOlder);
    this.update({
      ...rows,
      newCount: this.state.newCount + (keepOlder ? newEntries.length : 0),
      fresh: newEntries.map((event) => event.id),
    });
  }

  private connect() {
    if (!this.visible || !this.ready || this.stream || this.lifetime.signal.aborted) return;
    try {
      this.stream = this.source.openStream(this.filters, this.cursor, {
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
        reset: () => this.restart(),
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
    try {
      await this.fillGap(controller.signal);
    } catch {
      if (!controller.signal.aborted) this.scheduleRetry();
    }
  }

  private async fillGap(signal: AbortSignal) {
    let after = this.latestId;
    let more = true;
    while (more) {
      const page = await this.source.fetchPage(this.filters, { after, limit: 500 }, signal);
      if (signal.aborted) return;
      if (page.reset) return this.restart();
      this.receive(page.events);
      const next = page.next ?? page.events.at(-1)?.id ?? after;
      more = page.has_more && next > after;
      after = next;
    }
    this.recovery = undefined;
    // Keep the stream cursor so replay also catches repeats of older entries.
    this.connect();
  }
}
