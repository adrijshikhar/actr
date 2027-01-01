import * as React from 'react';
import { captureLogAnchor, logLeadingRows, PAGE_SIZE, restoreLogAnchor, shouldLoadLogPage, type LogDirection } from './runnerLogBuffer';
import type { RunnerLogSession, RunnerLogState } from './runnerLogSession';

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

function setViewportPosition(
  node: HTMLDivElement,
  state: RunnerLogState,
  rowHeight: number,
  position: ViewportPosition
) {
  const changed = position.reset !== state.reset;
  if (changed || (position.follow && !state.hasNewer)) {
    node.scrollTop = Math.max(0, node.scrollHeight - node.clientHeight);
    if (changed) position.direction = 'older';
  } else if (position.anchor) {
    node.scrollTop = restoreLogAnchor(state, position.anchor, rowHeight);
  }
  position.reset = state.reset;
}

export function useRunnerLogViewport(
  node: HTMLDivElement | null,
  state: RunnerLogState,
  phone: boolean,
  session: React.RefObject<RunnerLogSession | null>,
  reload: () => void
) {
  const rowHeight = phone ? 40 : 20;
  const [view, setView] = React.useState({ top: 0, height: 0 });
  const p = React.useRef<ViewportPosition>({ top: 0, follow: true, direction: 'older', reset: 0, anchor: null });

  const measure = React.useCallback((scroll: boolean) => {
    if (!node) return;
    const { scrollTop: top, clientHeight: height, scrollHeight } = node;
    if (scroll && top !== p.current.top) p.current.direction = top < p.current.top ? 'older' : 'newer';
    p.current.top = top;
    p.current.follow = !state.hasNewer && scrollHeight - top - height <= 2;
    p.current.anchor = captureLogAnchor(state, top, rowHeight);
    setView((old) => old.top === top && old.height === height ? old : { top, height });
    session.current?.setViewport(p.current.follow, p.current.direction);
    if (height > 0 && shouldLoadLogPage(state, p.current.direction, top, height, rowHeight)) {
      void session.current?.loadPage(p.current.direction);
    }
  }, [node, rowHeight, session, state]);

  React.useLayoutEffect(() => {
    if (!node) return;
    setViewportPosition(node, state, rowHeight, p.current);
    measure(false);
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(() => {
      setViewportPosition(node, state, rowHeight, p.current);
      measure(false);
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, [node, measure, rowHeight, state]);

  const jumpToNewest = () => {
    if (!node) return;
    if (state.hasNewer) {
      node.focus({ preventScroll: true });
      reload();
      return;
    }
    node.scrollTop = Math.max(0, node.scrollHeight - node.clientHeight);
    measure(true);
    node.focus({ preventScroll: true });
  };

  const total = state.entries.length ? logLeadingRows(state) + state.entries.length + (state.hasNewer ? PAGE_SIZE : 0) : 0;
  return {
    rows: { rowHeight, ...visibleLogWindow(total, view.top, view.height, rowHeight) },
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
