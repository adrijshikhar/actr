import * as React from 'react';
import { captureLogAnchor, logLeadingRows, PAGE_SIZE, restoreLogAnchor, shouldLoadLogPage, type LogDirection, type LogRows } from './logBuffer';
import type { LogState } from './logSession';

export const ROW_HEIGHT = 32;
/** Phone rows wrap, so this is only an estimate. */
export const PHONE_ROW_HEIGHT = 76;

function windowIsVisible() {
  return document.visibilityState !== 'hidden';
}

export function useLogOnScreen(node: HTMLElement | null) {
  const [intersects, setIntersects] = React.useState(false);
  const [visible, setVisible] = React.useState(windowIsVisible);
  React.useEffect(() => {
    const change = () => setVisible(windowIsVisible());
    document.addEventListener('visibilitychange', change);
    return () => document.removeEventListener('visibilitychange', change);
  }, []);
  React.useEffect(() => {
    if (!node) return;
    if (typeof IntersectionObserver === 'undefined') {
      setIntersects(true);
      return;
    }
    const observer = new IntersectionObserver(([entry]) => setIntersects(entry.isIntersecting));
    observer.observe(node);
    return () => observer.disconnect();
  }, [node]);
  return Boolean(node) && intersects && visible;
}

interface ViewportPosition {
  top: number;
  follow: boolean;
  direction: LogDirection;
  reset: number;
  anchor: ReturnType<typeof captureLogAnchor>;
}

const rowsOf = (node: HTMLElement) => [...node.querySelectorAll<HTMLElement>('[data-id]')];

// Rows of unknown height are measured in the page; fixed rows are computed.
function captureAnchor(node: HTMLElement, state: LogRows, flow: boolean) {
  if (!flow) return captureLogAnchor(state, node.scrollTop, ROW_HEIGHT);
  const row = rowsOf(node).find((element) => element.offsetTop + element.offsetHeight > node.scrollTop);
  return row ? { id: Number(row.dataset.id), offset: node.scrollTop - row.offsetTop } : null;
}

function restoreAnchor(node: HTMLElement, state: LogRows, anchor: { id: number; offset: number }, flow: boolean) {
  if (!flow) return restoreLogAnchor(state, anchor, ROW_HEIGHT);
  const row = rowsOf(node).find((element) => Number(element.dataset.id) >= anchor.id);
  return row ? row.offsetTop + anchor.offset : node.scrollTop;
}

function setViewportPosition(node: HTMLElement, state: LogState<{ id: number }>, flow: boolean, position: ViewportPosition) {
  const changed = position.reset !== state.reset;
  if (changed || (position.follow && !state.hasNewer)) {
    node.scrollTop = Math.max(0, node.scrollHeight - node.clientHeight);
    if (changed) position.direction = 'older';
  } else if (position.anchor) {
    node.scrollTop = restoreAnchor(node, state, position.anchor, flow);
  }
  position.reset = state.reset;
}

interface Loader {
  setViewport: (following: boolean, direction: LogDirection) => void;
  loadPage: (direction: LogDirection) => void;
}

export function useLogViewport(
  node: HTMLDivElement | null,
  state: LogState<{ id: number }>,
  flow: boolean,
  session: React.RefObject<Loader | null>,
  reload: () => void
) {
  const rowHeight = flow ? PHONE_ROW_HEIGHT : ROW_HEIGHT;
  const [view, setView] = React.useState({ top: 0, height: 0 });
  const p = React.useRef<ViewportPosition>({ top: 0, follow: true, direction: 'older', reset: 0, anchor: null });

  const measure = React.useCallback((scroll: boolean) => {
    if (!node) return;
    const { scrollTop: top, clientHeight: height, scrollHeight } = node;
    if (scroll && top !== p.current.top) p.current.direction = top < p.current.top ? 'older' : 'newer';
    p.current.top = top;
    p.current.follow = !state.hasNewer && scrollHeight - top - height <= 2;
    p.current.anchor = captureAnchor(node, state, flow);
    setView((old) => old.top === top && old.height === height ? old : { top, height });
    session.current?.setViewport(p.current.follow, p.current.direction);
    const index = flow ? state.entries.findIndex((entry) => entry.id === p.current.anchor?.id) : -1;
    const virtualTop = flow ? (logLeadingRows(state) + Math.max(0, index)) * rowHeight : top;
    if (height > 0 && shouldLoadLogPage(state, p.current.direction, virtualTop, height, rowHeight)) {
      session.current?.loadPage(p.current.direction);
    }
  }, [node, rowHeight, flow, session, state]);

  React.useLayoutEffect(() => {
    if (!node) return;
    setViewportPosition(node, state, flow, p.current);
    measure(false);
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(() => {
      setViewportPosition(node, state, flow, p.current);
      measure(false);
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, [node, measure, flow, state]);

  const jumpToNewest = () => {
    if (!node) return;
    node.focus({ preventScroll: true });
    if (state.hasNewer) return reload();
    node.scrollTop = Math.max(0, node.scrollHeight - node.clientHeight);
    measure(true);
  };

  const total = state.entries.length ? logLeadingRows(state) + state.entries.length + (state.hasNewer ? PAGE_SIZE : 0) : 0;
  return {
    window: visibleLogWindow(total, view.top, view.height, rowHeight),
    skeletonCount: Math.ceil((view.height || 200) / rowHeight),
    onScroll: () => measure(true),
    jumpToNewest,
  };
}

export function visibleLogWindow(total: number, top: number, height: number, rowHeight: number) {
  const overscan = 15;
  const first = Math.min(total, Math.max(0, Math.floor(top / rowHeight) - overscan));
  const last = Math.min(total, Math.ceil((top + height) / rowHeight) + overscan);
  return { first, last, total };
}
