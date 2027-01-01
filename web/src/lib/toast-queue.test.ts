import { describe, expect, it } from 'vitest';
import {
  createToastQueueState,
  dismissToast,
  enqueueToast,
  selectVisibleToasts,
  setDialogOpen,
} from './toast-queue';

describe('toast-queue priority and dialog hold', () => {
  it('orders connection-lost -> error -> progress -> rest so errors never wait behind success', () => {
    let state = createToastQueueState();
    state = enqueueToast(state, { id: 's1', kind: 'success', title: 'Saved 1' });
    state = enqueueToast(state, { id: 's2', kind: 'success', title: 'Saved 2' });
    state = enqueueToast(state, { id: 's3', kind: 'success', title: 'Saved 3' });
    state = enqueueToast(state, { id: 'e1', kind: 'error', title: 'Run failed' });
    state = enqueueToast(state, {
      id: 'c1',
      key: 'connection-lost',
      kind: 'warning',
      title: 'Connection lost',
      priorityGroup: 'connection',
    });

    const visible = selectVisibleToasts(state, false);
    expect(visible.map((t) => t.id)).toEqual(['c1', 'e1', 's1']);
    expect(selectVisibleToasts(state, true).map((t) => t.id)).toEqual(['c1']);
  });

  it('holds non-dialog toasts while a dialog is open and releases when closed', () => {
    let state = createToastQueueState();
    state = setDialogOpen(state, true);
    state = enqueueToast(state, { id: 's1', kind: 'success', title: 'Background done' });
    expect(selectVisibleToasts(state, false)).toEqual([]);

    state = setDialogOpen(state, false);
    expect(selectVisibleToasts(state, false).map((t) => t.id)).toEqual(['s1']);
  });
});

describe('toast-queue dedup and dismiss', () => {
  it('replaces connection-lost warning with connected-again success in place / dedupes by key', () => {
    let state = createToastQueueState();
    state = enqueueToast(state, { id: 'lost-1', key: 'connection', kind: 'warning', title: 'Connection lost', priorityGroup: 'connection' });
    state = enqueueToast(state, { id: 'lost-2', key: 'connection', kind: 'warning', title: 'Connection lost', priorityGroup: 'connection' });
    expect(state.items).toHaveLength(1);
    expect(state.items[0].id).toBe('lost-2');

    state = enqueueToast(state, { id: 'e1', kind: 'error', title: 'Run failed' });
    state = enqueueToast(state, { id: 'back-1', key: 'connection', kind: 'success', title: 'Connected again', priorityGroup: 'connection' });
    expect(state.items[0].id).toBe('back-1');
    expect(state.items[0].title).toBe('Connected again');
    expect(state.items[0].kind).toBe('success');
  });

  it('dismisses toast and promotes queued item', () => {
    let state = createToastQueueState();
    state = enqueueToast(state, { id: '1', kind: 'info', title: 'A' });
    state = enqueueToast(state, { id: '2', kind: 'info', title: 'B' });
    state = enqueueToast(state, { id: '3', kind: 'info', title: 'C' });
    state = enqueueToast(state, { id: '4', kind: 'info', title: 'D' });

    state = dismissToast(state, '2');
    expect(selectVisibleToasts(state, false).map((t) => t.id)).toEqual(['1', '3', '4']);
  });
});
