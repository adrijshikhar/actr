import { apiPath } from './server';
import { authHeaders } from './session';

export interface EventStreamHandlers {
  open(): void;
  error(): void;
  event(type: string, data: string, lastEventId: string): void;
}

/**
 * Opens an SSE stream over fetch with session headers and parses events until closed or ended.
 */
export function openEventStream(path: string, handlers: EventStreamHandlers): () => void {
  const controller = new AbortController();
  let reader: ReadableStreamDefaultReader<Uint8Array> | undefined;
  let closed = false;
  let errored = false;

  const fail = () => {
    if (closed || errored) return;
    errored = true;
    handlers.error();
  };

  void (async () => {
    try {
      const response = await fetch(apiPath(path), {
        headers: {
          Accept: 'text/event-stream',
          'X-Actr-Web': '1',
          ...authHeaders(),
        },
        signal: controller.signal,
      });
      if (closed) return;
      const mediaType = response.headers.get('Content-Type')?.split(';')[0].trim().toLowerCase();
      if (!response.ok || !response.body || mediaType !== 'text/event-stream') {
        void response.body?.cancel().catch(() => {});
        fail();
        return;
      }

      handlers.open();
      if (closed) return;

      reader = response.body.getReader();
      const decoder = new TextDecoder('utf-8');
      let buffer = '';
      let eventType = '';
      let dataLines: string[] = [];
      let lastEventId = '';

      const processLine = (line: string) => {
        if (line === '') {
          if (dataLines.length > 0) {
            const type = eventType || 'message';
            const data = dataLines.join('\n');
            eventType = '';
            dataLines = [];
            if (!closed) handlers.event(type, data, lastEventId);
          } else {
            eventType = '';
          }
          return;
        }
        if (line.startsWith(':')) return;

        const colonIdx = line.indexOf(':');
        const field = colonIdx === -1 ? line : line.slice(0, colonIdx);
        let value = colonIdx === -1 ? '' : line.slice(colonIdx + 1);
        if (value.startsWith(' ')) value = value.slice(1);

        if (field === 'event') {
          eventType = value;
        } else if (field === 'data') {
          dataLines.push(value);
        } else if (field === 'id' && !value.includes('\0')) {
          lastEventId = value;
        }
      };

      let scanned = 0; // how far the buffer holds no line break
      let skipLineFeed = false; // the \n of a \r\n, which may come with the next chunk

      const drainLines = () => {
        while (!closed) {
          if (skipLineFeed && buffer) {
            if (buffer[0] === '\n') buffer = buffer.slice(1);
            skipLineFeed = false;
          }
          while (scanned < buffer.length && buffer[scanned] !== '\n' && buffer[scanned] !== '\r') scanned++;
          if (scanned === buffer.length) break;

          const line = buffer.slice(0, scanned);
          skipLineFeed = buffer[scanned] === '\r';
          buffer = buffer.slice(scanned + 1);
          scanned = 0;
          processLine(line);
        }
      };

      while (!closed) {
        const { done, value } = await reader.read();
        if (closed) return;
        if (done) {
          buffer += decoder.decode();
          drainLines();
          fail();
          return;
        }
        buffer += decoder.decode(value, { stream: true });
        drainLines();
      }
    } catch {
      fail();
    }
  })();

  return () => {
    if (closed) return;
    closed = true;
    controller.abort();
    if (reader) {
      void reader.cancel().catch(() => {});
    }
  };
}
