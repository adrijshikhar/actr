export type ToastKind = 'error' | 'warning' | 'progress' | 'info' | 'success';
export type ToastPriorityGroup = 'connection' | 'default';

export interface ToastAction {
  label: string;
  arrow?: boolean;
  onClick: () => void;
}

export interface ToastItemInput {
  id: string;
  key?: string;
  kind: ToastKind;
  title: string;
  description?: string;
  action?: ToastAction;
  /** Up to two small Secondary buttons (the retry toast). */
  actions?: ToastAction[];
  priorityGroup?: ToastPriorityGroup;
  createdAt?: number;
}

export interface ToastItem extends ToastItemInput {
  priorityGroup: ToastPriorityGroup;
  createdAt: number;
}

export interface ToastQueueState {
  items: ToastItem[];
  dialogOpen: boolean;
}

export function createToastQueueState(dialogOpen = false): ToastQueueState {
  return { items: [], dialogOpen };
}

function getPriorityRank(item: ToastItem): number {
  if (item.priorityGroup === 'connection') return 0;
  switch (item.kind) {
    case 'error':
      return 1;
    case 'progress':
      return 2;
    case 'warning':
      return 3;
    case 'info':
      return 4;
    case 'success':
      return 5;
  }
}

function sortToastItems(items: ToastItem[]): ToastItem[] {
  return [...items].sort((a, b) => {
    const rankDiff = getPriorityRank(a) - getPriorityRank(b);
    if (rankDiff !== 0) return rankDiff;
    return a.createdAt - b.createdAt;
  });
}

export function enqueueToast(state: ToastQueueState, input: ToastItemInput): ToastQueueState {
  const nextItem: ToastItem = {
    ...input,
    priorityGroup: input.priorityGroup ?? 'default',
    createdAt: input.createdAt ?? Date.now(),
  };

  let nextItems: ToastItem[];
  if (nextItem.key) {
    const idx = state.items.findIndex((item) => item.key === nextItem.key);
    if (idx !== -1) {
      nextItems = state.items.map((item, i) => (i === idx ? nextItem : item));
      return { ...state, items: sortToastItems(nextItems) };
    }
  }

  const existingIdx = state.items.findIndex((item) => item.id === nextItem.id);
  if (existingIdx !== -1) {
    nextItems = state.items.map((item, i) => (i === existingIdx ? nextItem : item));
  } else {
    nextItems = [...state.items, nextItem];
  }

  return { ...state, items: sortToastItems(nextItems) };
}

export function dismissToast(state: ToastQueueState, id: string): ToastQueueState {
  return {
    ...state,
    items: state.items.filter((item) => item.id !== id),
  };
}

export function setDialogOpen(state: ToastQueueState, dialogOpen: boolean): ToastQueueState {
  return { ...state, dialogOpen };
}

export function selectVisibleToasts(state: ToastQueueState, isPhone: boolean): ToastItem[] {
  if (state.dialogOpen) return [];
  const maxVisible = isPhone ? 1 : 3;
  return state.items.slice(0, maxVisible);
}

export function getToastAutoDismissMs(kind: ToastKind): number | null {
  if (kind === 'success') return 5000;
  if (kind === 'info') return 10000;
  return null;
}
