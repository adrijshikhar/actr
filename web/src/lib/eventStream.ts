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
      if (!response.ok || !response.body) {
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

      const drainLines = (eof: boolean) => {
        while (!closed) {
          let sepIdx = -1;
          for (let i = 0; i < buffer.length; i++) {
            const ch = buffer[i];
            if (ch === '\n' || ch === '\r') {
              sepIdx = i;
              break;
            }
          }
          if (sepIdx === -1) break;
          // Hold a trailing \r until the next chunk arrives so \r\n split across chunks stays one break.
          if (!eof && buffer[sepIdx] === '\r' && sepIdx === buffer.length - 1) break;

          const line = buffer.slice(0, sepIdx);
          const nextStart =
            buffer[sepIdx] === '\r' && buffer[sepIdx + 1] === '\n' ? sepIdx + 2 : sepIdx + 1;
          buffer = buffer.slice(nextStart);
          processLine(line);
        }
      };

      while (!closed) {
        const { done, value } = await reader.read();
        if (closed) return;
        if (done) {
          buffer += decoder.decode();
          drainLines(true);
          fail();
          return;
        }
        buffer += decoder.decode(value, { stream: true });
        drainLines(false);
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
