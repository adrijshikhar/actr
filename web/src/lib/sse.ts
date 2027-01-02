// Typed Server-Sent Events (SSE) Manager for actr web dashboard
import type { RunnerMetrics, StepMetadata, RunRecord } from './api';
import { openEventStream } from './eventStream';

export interface SSELogEvent {
  type: string;
  step_id?: string;
  line?: string;
  log_line?: string;
  job_id?: string;
  repo_alias?: string;
  step?: StepMetadata | any;
  job?: RunRecord | any;
  [key: string]: any;
}

export interface SSESubscriptionOptions {
  onOpen?: () => void;
  onError?: (err: Event) => void;
  reconnectIntervalMs?: number;
  maxReconnectIntervalMs?: number;
}

const LOG_EVENT_TYPES = new Set([
  'message',
  'log',
  'step_start',
  'step_finish',
  'step_complete',
  'job_start',
  'job_complete',
  'step_started',
  'step_finished',
  'run_started',
  'run_finished',
]);

function subscribeStream(
  url: string,
  onStreamEvent: (type: string, data: string) => void,
  options?: SSESubscriptionOptions
): () => void {
  let isClosed = false;
  let closeStream: (() => void) | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | null = null;
  const initialBackoffMs = options?.reconnectIntervalMs || 1000;
  let backoffMs = initialBackoffMs;
  const maxBackoffMs = options?.maxReconnectIntervalMs || 8000;

  const connect = () => {
    if (isClosed) return;

    closeStream = openEventStream(url, {
      open: () => {
        if (isClosed) return;
        backoffMs = initialBackoffMs;
        options?.onOpen?.();
      },
      event: (type, data) => {
        if (isClosed) return;
        onStreamEvent(type, data);
      },
      error: () => {
        closeStream = null;
        if (isClosed) return;
        options?.onError?.(new Event('error'));
        if (!isClosed) {
          retryTimer = setTimeout(() => {
            retryTimer = null;
            backoffMs = Math.min(backoffMs * 1.5, maxBackoffMs);
            connect();
          }, backoffMs);
        }
      },
    });
  };

  connect();

  return () => {
    isClosed = true;
    if (retryTimer) {
      clearTimeout(retryTimer);
      retryTimer = null;
    }
    if (closeStream) {
      closeStream();
      closeStream = null;
    }
  };
}

/**
 * Subscribes to real-time logs and step events for a specific run.
 * Automatically handles reconnection and cleanup.
 */
export function subscribeLogs(
  runId: string,
  onEvent: (event: SSELogEvent) => void,
  options?: SSESubscriptionOptions
): () => void {
  return subscribeStream(
    `/api/runs/${encodeURIComponent(runId)}/logs/stream`,
    (type, raw) => {
      if (!LOG_EVENT_TYPES.has(type)) return;
      try {
        const data = JSON.parse(raw) as SSELogEvent;
        data.type = data.type || type;
        if (data.line && !data.log_line) {
          data.log_line = data.line;
        }
        if (!data.line && data.log_line) {
          data.line = data.log_line;
        }
        if (type.startsWith('step_') && !data.step) {
          data.step = { ...data };
        }
        if ((type.startsWith('job_') || type.startsWith('run_')) && !data.job) {
          data.job = { ...data };
        }
        onEvent(data);
      } catch (err) {
        console.warn('Failed to parse SSE log data:', raw, err);
      }
    },
    options
  );
}

/**
 * Subscribes to live host and runner metrics snapshots streamed every 1s.
 * Automatically handles reconnection and cleanup.
 */
export function subscribeMetrics(
  onMetrics: (metrics: RunnerMetrics) => void,
  options?: SSESubscriptionOptions
): () => void {
  return subscribeStream(
    '/api/metrics/stream',
    (type, raw) => {
      if (type !== 'message' && type !== 'metrics') return;
      try {
        const data = JSON.parse(raw) as RunnerMetrics;
        onMetrics(data);
      } catch (err) {
        console.warn('Failed to parse SSE metrics data:', raw, err);
      }
    },
    options
  );
}
