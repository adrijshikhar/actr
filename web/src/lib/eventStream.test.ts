import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { openEventStream, type EventStreamHandlers } from './eventStream';
import { subscribeLogs, subscribeMetrics } from './sse';
import { openDaemonLogStream, EMPTY_DAEMON_FILTERS } from '@/views/daemon-log/daemonLogApi';
import { openRunnerEventStream, EMPTY_RUNNER_FILTERS } from '@/views/runners/runnerEventsApi';

function streamResponse(chunks: (Uint8Array | string)[], opts?: { failAfter?: number; hang?: boolean }) {
  const encoder = new TextEncoder();
  let index = 0;
  const body = new ReadableStream<Uint8Array>({
    pull(controller) {
      if (opts?.failAfter !== undefined && index >= opts.failAfter) {
        controller.error(new Error('stream broken'));
        return;
      }
      if (index >= chunks.length) {
        if (!opts?.hang) controller.close();
        return;
      }
      const next = chunks[index++];
      controller.enqueue(typeof next === 'string' ? encoder.encode(next) : next);
    },
  });
  return new Response(body, { status: 200, headers: { 'Content-Type': 'text/event-stream' } });
}

function makeHandlers() {
  const events: Array<{ type: string; data: string; lastEventId: string }> = [];
  const handlers: EventStreamHandlers = {
    open: vi.fn(),
    error: vi.fn(),
    event: vi.fn((type, data, lastEventId) => {
      events.push({ type, data, lastEventId });
    }),
  };
  return { handlers, events };
}

describe('openEventStream', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
    localStorage.clear();
    vi.restoreAllMocks();
  });

  it('joins a line and a UTF-8 character split over chunks', async () => {
    // "café" -> "caf" + 0xC3 (first byte of é) in chunk 1, 0xA9 (second byte of é) + rest in chunk 2
    const bytes = new TextEncoder().encode('data: café\n\n');
    const splitAt = bytes.indexOf(0xc3) + 1;
    const chunk1 = bytes.slice(0, splitAt);
    const chunk2 = bytes.slice(splitAt);

    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse([chunk1, chunk2])));
    const { handlers, events } = makeHandlers();

    openEventStream('/api/metrics/stream', handlers);
    await vi.waitFor(() => expect(handlers.error).toHaveBeenCalledTimes(1));

    expect(handlers.open).toHaveBeenCalledTimes(1);
    expect(events).toEqual([{ type: 'message', data: 'café', lastEventId: '' }]);
  });

  it('reads \\r\\n, several data lines, comments and the id', async () => {
    const chunk1 = ': keepalive\r\nid: 42\r\nevent: daemon-log\r';
    const chunk2 = '\ndata: first line\r\ndata: second line\r\n\r\n';
    const chunk3 = 'data: default event\r\n\r\n';

    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse([chunk1, chunk2, chunk3])));
    const { handlers, events } = makeHandlers();

    openEventStream('/api/daemon-log/stream', handlers);
    await vi.waitFor(() => expect(handlers.error).toHaveBeenCalledTimes(1));

    expect(events).toEqual([
      { type: 'daemon-log', data: 'first line\nsecond line', lastEventId: '42' },
      { type: 'message', data: 'default event', lastEventId: '42' },
    ]);
  });

  it('refuses an answer that is not an event stream', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('<html></html>', { status: 200, headers: { 'Content-Type': 'text/html' } })));
    const { handlers } = makeHandlers();
    openEventStream('/api/metrics/stream', handlers);
    await vi.waitFor(() => expect(handlers.error).toHaveBeenCalledTimes(1));
    expect(handlers.open).not.toHaveBeenCalled();
  });

  it('reads a long line that comes in many small chunks', async () => {
    const text = 'x'.repeat(5000);
    const chunks = `data: ${text}\n\ndata: next\n\n`.match(/[\s\S]{1,7}/g)!;
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse(chunks)));
    const { handlers, events } = makeHandlers();
    openEventStream('/api/metrics/stream', handlers);
    await vi.waitFor(() => expect(handlers.error).toHaveBeenCalledTimes(1));
    expect(events.map((e) => e.data)).toEqual([text, 'next']);
  });

  it('takes \\r\\n cut between two chunks as one break', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse(['data: a\r', '\ndata: b\r', '\n\r', '\n'])));
    const { handlers, events } = makeHandlers();
    openEventStream('/api/metrics/stream', handlers);
    await vi.waitFor(() => expect(handlers.error).toHaveBeenCalledTimes(1));
    expect(events.map((e) => e.data)).toEqual(['a\nb']);
  });

  it('delivers an event of a CR-only stream that goes quiet', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse(['data: quiet\r\r'], { hang: true })));
    const { handlers, events } = makeHandlers();
    const close = openEventStream('/api/metrics/stream', handlers);
    await vi.waitFor(() => expect(events.map((e) => e.data)).toEqual(['quiet']));
    close();
  });

  it('calls error once on status 401, on a broken stream and at the end', async () => {
    // 1) Status 401
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('unauthorized', { status: 401 })));
    const h401 = makeHandlers();
    openEventStream('/api/metrics/stream', h401.handlers);
    await vi.waitFor(() => expect(h401.handlers.error).toHaveBeenCalledTimes(1));
    expect(h401.handlers.open).not.toHaveBeenCalled();

    // 2) Broken stream
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse(['data: ok\n\n'], { failAfter: 1 })));
    const hBroken = makeHandlers();
    openEventStream('/api/metrics/stream', hBroken.handlers);
    await vi.waitFor(() => expect(hBroken.handlers.error).toHaveBeenCalledTimes(1));
    expect(hBroken.handlers.open).toHaveBeenCalledTimes(1);
    expect(hBroken.events).toHaveLength(1);

    // 3) Normal end of stream
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(streamResponse(['data: bye\n\n'])));
    const hEnd = makeHandlers();
    openEventStream('/api/metrics/stream', hEnd.handlers);
    await vi.waitFor(() => expect(hEnd.handlers.error).toHaveBeenCalledTimes(1));
    expect(hEnd.handlers.open).toHaveBeenCalledTimes(1);
    expect(hEnd.events).toHaveLength(1);
  });

  it('calls nothing after close', async () => {
    let seenSignal: AbortSignal | undefined;
    const fetchMock = vi.fn((_url: string, init?: RequestInit) => {
      seenSignal = init?.signal ?? undefined;
      return new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')));
      });
    });
    vi.stubGlobal('fetch', fetchMock);
    const { handlers } = makeHandlers();

    const close = openEventStream('/api/metrics/stream', handlers);
    expect(seenSignal?.aborted).toBe(false);
    close();
    expect(seenSignal?.aborted).toBe(true);

    await Promise.resolve();
    await Promise.resolve();
    expect(handlers.open).not.toHaveBeenCalled();
    expect(handlers.event).not.toHaveBeenCalled();
    expect(handlers.error).not.toHaveBeenCalled();
  });

  it('sends the session header', async () => {
    localStorage.setItem('actr.session', 'proof-123');
    const fetchMock = vi.fn().mockResolvedValue(streamResponse([]));
    vi.stubGlobal('fetch', fetchMock);
    const { handlers } = makeHandlers();

    openEventStream('/api/metrics/stream', handlers);
    await vi.waitFor(() => expect(handlers.error).toHaveBeenCalledTimes(1));

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/metrics/stream');
    expect(init.headers).toEqual({
      Accept: 'text/event-stream',
      'X-Actr-Web': '1',
      'X-Actr-Session': 'proof-123',
    });
  });
});

describe('stream callers', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('daemonLogApi delivers daemon-log and reset, ignores others, and calls error on bad JSON', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        streamResponse(
          [
            'id: 7\nevent: other\ndata: {}\n\n',
            'id: 8\nevent: daemon-log\ndata: {"id":8,"time":"t","level":"info","message":"hi","fields":""}\n\n',
            'id: 9\nevent: reset\ndata: {}\n\n',
            'id: 10\nevent: daemon-log\ndata: {not-json\n\n',
          ],
          { hang: true }
        )
      )
    );
    const handlers = {
      open: vi.fn(),
      error: vi.fn(),
      event: vi.fn(),
      reset: vi.fn(),
    };

    const close = openDaemonLogStream(EMPTY_DAEMON_FILTERS, 0, handlers);
    await vi.waitFor(() => expect(handlers.error).toHaveBeenCalledTimes(1));
    close();

    expect(handlers.open).toHaveBeenCalledTimes(1);
    expect(handlers.event).toHaveBeenCalledTimes(1);
    expect(handlers.event).toHaveBeenCalledWith(
      { id: 8, time: 't', level: 'info', message: 'hi', fields: '' },
      8
    );
    expect(handlers.reset).toHaveBeenCalledTimes(1);
  });

  it('runnerEventsApi delivers runner-event, ignores others, and calls error on bad JSON', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        streamResponse(
          [
            'id: 1\nevent: ping\ndata: {}\n\n',
            'id: 2\nevent: runner-event\ndata: {"id":2,"at":"t","last_at":"t","level":"info","runner":"r1","message":"up","count":1}\n\n',
            'id: 3\nevent: runner-event\ndata: bad\n\n',
          ],
          { hang: true }
        )
      )
    );
    const handlers = {
      open: vi.fn(),
      error: vi.fn(),
      event: vi.fn(),
    };

    const close = openRunnerEventStream(EMPTY_RUNNER_FILTERS, 0, handlers);
    await vi.waitFor(() => expect(handlers.error).toHaveBeenCalledTimes(1));
    close();

    expect(handlers.open).toHaveBeenCalledTimes(1);
    expect(handlers.event).toHaveBeenCalledTimes(1);
    expect(handlers.event).toHaveBeenCalledWith(
      expect.objectContaining({ id: 2, runner: 'r1', message: 'up' }),
      2
    );
  });

  it('sse subscribeLogs and subscribeMetrics filter event names and normalize log payloads', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        streamResponse(
          [
            'event: ignored\ndata: {"line":"skip"}\n\n',
            'event: log\ndata: {"line":"hello"}\n\n',
            'event: step_start\ndata: {"id":"s1","name":"build"}\n\n',
          ],
          { hang: true }
        )
      )
    );
    const receivedLogs: unknown[] = [];
    const onOpen = vi.fn();
    const unsubLogs = subscribeLogs('run-1', (e) => receivedLogs.push(e), { onOpen });
    await vi.waitFor(() => expect(receivedLogs).toHaveLength(2));
    unsubLogs();

    expect(onOpen).toHaveBeenCalledTimes(1);
    expect(receivedLogs[0]).toMatchObject({ type: 'log', line: 'hello', log_line: 'hello' });
    expect(receivedLogs[1]).toMatchObject({ type: 'step_start', step: { id: 's1', name: 'build' } });

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        streamResponse(
          [
            'event: ignored\ndata: {"cpu_percent":99}\n\n',
            'event: metrics\ndata: {"cpu_percent":12}\n\n',
          ],
          { hang: true }
        )
      )
    );
    const receivedMetrics: unknown[] = [];
    const unsubMetrics = subscribeMetrics((m) => receivedMetrics.push(m));
    await vi.waitFor(() => expect(receivedMetrics).toHaveLength(1));
    unsubMetrics();

    expect(receivedMetrics[0]).toEqual({ cpu_percent: 12 });
  });
});
