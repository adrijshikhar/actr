import { useState, useEffect, useLayoutEffect, useRef, useMemo, useCallback } from 'react';
import { ArrowDown } from 'lucide-react';
import type { LogTimeMode } from '@/lib/format';
import { cn } from '@/lib/utils';
import { isEndGroupLine, parseLogLine, stripAnsi, type ParsedLogLine } from '@/views/run-detail/log-lines';
import {
  LogEmptyState,
  LogLineRow,
  LogSearchBar,
  useLogViewerShortcuts,
} from '@/views/run-detail/LogViewerParts';
import { LogPhoneTools, LogToolbar } from '@/views/run-detail/LogToolbar';

export { stripAnsi };

export interface LogViewerProps {
  logs: string[];
  isLoading?: boolean;
  isStreaming?: boolean;
  isWaiting?: boolean;
  className?: string;
  /** The chosen step, shown in the head. */
  title?: string;
  /** Id of the shown log: another one opens at its end. */
  source?: string | null;
  emptyMessage?: string;
  onReload?: () => void | Promise<void>;
  logTimes?: LogTimeMode;
  isPhone?: boolean;
}

// The height of `LogLineRow` on the desktop (`h-5`).
const LINE_HEIGHT = 20;
const OVERSCAN = 15;

function parseAllLogLines(logs: string[], logTimes: LogTimeMode): ParsedLogLine[] {
  const result: ParsedLogLine[] = [];
  let prevFailHeader = false;
  for (const raw of logs) {
    const parsed = parseLogLine(raw ?? '', logTimes, prevFailHeader);
    result.push(parsed);
    const isFail = /^\s*---\s*FAIL:/.test(parsed.plainMessage);
    prevFailHeader = isFail || (prevFailHeader && /^\s+\S+:\d+:/.test(parsed.plainMessage));
  }
  return result;
}

function findSearchMatches(parsedLines: ParsedLogLine[], query: string): number[] {
  if (!query.trim()) return [];
  const q = query.toLowerCase();
  const matches: number[] = [];
  parsedLines.forEach((line, idx) => {
    if (line.plainMessage.toLowerCase().includes(q) || line.time?.toLowerCase().includes(q)) {
      matches.push(idx);
    }
  });
  return matches;
}

/** Lines dropped from the front of a capped tail, or -1 when next does not continue previous. */
function evictedLineCount(previous: string[], next: string[]): number {
  if (previous === next) return 0;
  return previous.findIndex((first, removed) => first === next[0] && previous.length - removed <= next.length
    && previous.slice(removed).every((line, i) => line === next[i]));
}

function useContainerMetrics(
  containerRef: React.RefObject<HTMLDivElement | null>,
  isFullscreen: boolean,
  isPhone: boolean
) {
  const [containerHeight, setContainerHeight] = useState(480);
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    setContainerHeight(el.clientHeight || 480);
    const ro = new ResizeObserver((entries) => {
      for (const entry of entries) {
        if (entry.contentRect.height > 0) setContainerHeight(entry.contentRect.height);
      }
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, [containerRef, isFullscreen, isPhone]);
  return { containerHeight, setContainerHeight };
}

function LogViewportBody({
  parsedLines,
  isLoading,
  isStreaming,
  emptyMessage,
  isPhone,
  searchQuery,
  matchSet,
  activeMatchLine,
  startIndex,
  endIndex,
  phonePage, setPhonePage,
}: {
  parsedLines: ParsedLogLine[];
  isLoading: boolean;
  isStreaming: boolean;
  emptyMessage: string;
  isPhone: boolean;
  searchQuery: string;
  matchSet: Set<number>;
  activeMatchLine?: number;
  startIndex: number;
  endIndex: number;
  phonePage: number; setPhonePage: React.Dispatch<React.SetStateAction<number>>;
}) {
  if (parsedLines.length === 0) {
    return <LogEmptyState isLoading={isLoading} isStreaming={isStreaming} emptyMessage={emptyMessage} />;
  }
  if (isPhone) {
    const end = Math.max(0, parsedLines.length - phonePage * 500);
    const start = Math.max(0, end - 500);
    return (
      <div>
        {start > 0 && <button className="label-14 min-h-11 px-4 text-blue-900" onClick={() => setPhonePage((p) => p + 1)}>Earlier lines</button>}
        {phonePage > 0 && <button className="label-14 min-h-11 px-4 text-blue-900" onClick={() => setPhonePage((p) => p - 1)}>Later lines</button>}
        {parsedLines.slice(start, end).map((parsed, offset) => {
          const idx = start + offset;
          return <LogLineRow key={idx} lineIdx={idx} parsed={parsed} isPhone searchQuery={searchQuery} isMatch={matchSet.has(idx)} isCurrentMatch={activeMatchLine === idx} />;
        })}
      </div>
    );
  }
  return (
    <div style={{ height: parsedLines.length * LINE_HEIGHT }} className="relative w-full min-w-max">
      <div style={{ transform: `translateY(${startIndex * LINE_HEIGHT}px)` }} className="absolute inset-x-0 top-0">
        {parsedLines.slice(startIndex, endIndex).map((parsed, offset) => {
          const idx = startIndex + offset;
          return (
            <LogLineRow key={idx} lineIdx={idx} parsed={parsed} isPhone={false} digits={String(parsedLines.length).length} searchQuery={searchQuery} isMatch={matchSet.has(idx)} isCurrentMatch={activeMatchLine === idx} />
          );
        })}
      </div>
    </div>
  );
}

function useLogViewerController(rawLogs: string[], logTimes: LogTimeMode, isPhone: boolean, source?: string | null) {
  const panelRef = useRef<HTMLDivElement>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const [isStickyPinned, setIsStickyPinned] = useState(true);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [isSearchOpen, setIsSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [activeMatchIndex, setActiveMatchIndex] = useState(0);
  const [copied, setCopied] = useState(false);
  const [scrollTop, setScrollTop] = useState(0);
  const [phonePage, setPhonePage] = useState(0);
  const pendingPhoneMatch = useRef<number | null>(null);
  const previousMatch = useRef<{ query: string; index: number; matches: number[]; logs: string[]; isPhone: boolean } | null>(null);
  const lastScroll = useRef({ top: 0, lineCount: 0 });
  // Lines, matches and eviction all count the shown lines.
  const logs = useMemo(() => rawLogs.filter((line) => !isEndGroupLine(line ?? '')), [rawLogs]);

  const { containerHeight, setContainerHeight } = useContainerMetrics(containerRef, isFullscreen, isPhone);
  const parsedLines = useMemo(() => parseAllLogLines(logs, logTimes), [logs, logTimes]);
  const searchMatches = useMemo(() => findSearchMatches(parsedLines, searchQuery), [parsedLines, searchQuery]);

  useEffect(() => { setActiveMatchIndex(0); }, [searchQuery]);
  useEffect(() => { setPhonePage((page) => Math.min(page, Math.max(0, Math.ceil(parsedLines.length / 500) - 1))); }, [parsedLines.length]);
  const activeMatchLine = searchMatches[activeMatchIndex];
  // Before the match effect: an open search still jumps to its match.
  useLayoutEffect(() => { setIsStickyPinned(true); setPhonePage(0); }, [source]);
  useLayoutEffect(() => {
    const lineIdx = activeMatchLine;
    const previous = previousMatch.current;
    const selected = { query: searchQuery, index: activeMatchIndex, matches: searchMatches, logs, isPhone };
    if (previous && previous.query === searchQuery && previous.index === activeMatchIndex && previous.isPhone === isPhone) {
      const evicted = evictedLineCount(previous.logs, logs);
      if (evicted >= 0) {
        // Matches are numbered from the top, so evicted ones shift the selected number, not the selected line.
        const index = Math.max(0, activeMatchIndex - previous.matches.filter((line) => line < evicted).length);
        previousMatch.current = searchMatches.length ? { ...selected, index } : null;
        const before = previous.matches[previous.index];
        // Keep the selected line in view while it survives, unless the reader went elsewhere.
        if (before !== undefined && before >= evicted) {
          if (!isPhone) { if (containerRef.current) containerRef.current.scrollTop -= evicted * LINE_HEIGHT; }
          else if (Math.floor((previous.logs.length - 1 - before) / 500) === phonePage) setPhonePage(Math.floor((logs.length - 1 - before + evicted) / 500));
        }
        setActiveMatchIndex(index);
        return;
      }
    }
    previousMatch.current = lineIdx === undefined ? null : selected;
    pendingPhoneMatch.current = null;
    if (lineIdx === undefined || !containerRef.current) return;
    setIsStickyPinned(false);
    if (isPhone) {
      pendingPhoneMatch.current = lineIdx;
      setPhonePage(Math.floor((parsedLines.length - 1 - lineIdx) / 500));
      return;
    }
    containerRef.current.scrollTo({ top: Math.max(0, lineIdx * LINE_HEIGHT - containerHeight / 2), behavior: 'smooth' });
  }, [searchQuery, activeMatchIndex, activeMatchLine, isPhone, logs]);
  useEffect(() => {
    const container = containerRef.current;
    const line = pendingPhoneMatch.current === null ? null : container?.querySelector<HTMLElement>(`#log-line-${pendingPhoneMatch.current}`);
    if (!container || !line) return;
    line.scrollIntoView({ block: 'center', behavior: 'smooth' });
    pendingPhoneMatch.current = null;
  }, [phonePage, activeMatchLine, searchQuery, isPhone]);
  useEffect(() => {
    if (!isStickyPinned || !containerRef.current) return;
    containerRef.current.scrollTop = containerRef.current.scrollHeight;
    lastScroll.current = { top: containerRef.current.scrollTop, lineCount: logs.length };
  }, [logs, isStickyPinned]);

  useLogViewerShortcuts(panelRef, searchInputRef, isSearchOpen, isFullscreen, setIsSearchOpen, setSearchQuery, setIsFullscreen);

  const handleScroll = useCallback(() => {
    if (!containerRef.current) return;
    const { scrollTop: st, scrollHeight, clientHeight } = containerRef.current;
    setScrollTop(st);
    setContainerHeight(clientHeight);
    // Scrolling up never resumes following: a jump to a match starts near the bottom. A shorter log can move the view up by itself.
    const canResume = st > lastScroll.current.top || logs.length < lastScroll.current.lineCount;
    lastScroll.current = { top: st, lineCount: logs.length };
    setIsStickyPinned((pinned) => scrollHeight - st - clientHeight < 40 && (pinned || canResume));
  }, [setContainerHeight, logs.length]);

  return {
    panelRef, containerRef, searchInputRef, isStickyPinned, setIsStickyPinned,
    isFullscreen, setIsFullscreen, isSearchOpen, setIsSearchOpen, searchQuery, setSearchQuery,
    activeMatchIndex, setActiveMatchIndex, copied, setCopied, scrollTop, containerHeight,
    parsedLines, searchMatches, handleScroll, phonePage, setPhonePage,
  };
}

export function LogViewer({
  logs = [], isLoading = false, isStreaming = false, isWaiting = isStreaming, className, title,
  emptyMessage = 'No log output recorded.', onReload, logTimes = 'utc', isPhone = false, source,
}: LogViewerProps) {
  const c = useLogViewerController(logs, logTimes, isPhone, source);
  const startIndex = Math.max(0, Math.floor(c.scrollTop / LINE_HEIGHT) - OVERSCAN);
  const endIndex = Math.min(c.parsedLines.length, Math.ceil((c.scrollTop + c.containerHeight) / LINE_HEIGHT) + OVERSCAN);
  const copyTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => { if (copyTimer.current) clearTimeout(copyTimer.current); }, []);
  const matchSet = useMemo(() => new Set(c.searchMatches), [c.searchMatches]);
  const matchCount = Math.max(1, c.searchMatches.length);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(logs.map(stripAnsi).join('\n'));
      c.setCopied(true);
      if (copyTimer.current) clearTimeout(copyTimer.current);
      copyTimer.current = setTimeout(() => c.setCopied(false), 2000);
    } catch { /* Clipboard unavailable */ }
  };
  const toggleSearch = () => {
    c.setIsSearchOpen((p) => !p);
    if (c.isSearchOpen) c.setSearchQuery('');
  };
  const closeSearch = () => { c.setIsSearchOpen(false); c.setSearchQuery(''); c.panelRef.current?.focus(); };
  const resume = () => {
    if (!c.containerRef.current) return;
    c.setPhonePage(0);
    c.containerRef.current.scrollTop = c.containerRef.current.scrollHeight;
    c.setIsStickyPinned(true);
  };
  const tools = { isSearchOpen: c.isSearchOpen, copied: c.copied, canCopy: logs.length > 0, onToggleSearch: toggleSearch, onCopy: () => void handleCopy() };

  return (
    <div ref={c.panelRef} role="region" aria-label="Run log output" tabIndex={-1} className={cn('flex select-text flex-col overflow-hidden bg-background-100 focus:outline-hidden', !isPhone && 'rounded-md border', c.isFullscreen ? 'fixed inset-0 z-50 h-screen w-screen rounded-none border-0' : 'min-h-0 flex-1', className)}>
      {!isPhone && (
        <LogToolbar {...tools} logTimes={logTimes} lineCount={c.parsedLines.length} title={title} isStreaming={isStreaming} onReload={onReload}
          isFullscreen={c.isFullscreen} onToggleFullscreen={() => c.setIsFullscreen((p) => !p)} />
      )}
      {c.isSearchOpen && (
        <LogSearchBar inputRef={c.searchInputRef} isPhone={isPhone} query={c.searchQuery} matchCount={c.searchMatches.length} activeMatchIndex={c.activeMatchIndex} onChangeQuery={c.setSearchQuery} onPrev={() => c.setActiveMatchIndex((p) => (p - 1 + c.searchMatches.length) % matchCount)} onNext={() => c.setActiveMatchIndex((p) => (p + 1) % matchCount)} onClose={closeSearch} />
      )}
      <div ref={c.containerRef} onScroll={c.handleScroll} className={cn('relative flex-1 select-text overflow-y-auto', isPhone ? 'overflow-x-hidden pb-20 pt-1' : 'overflow-x-auto py-2')}>
        <LogViewportBody phonePage={c.phonePage} setPhonePage={c.setPhonePage} parsedLines={c.parsedLines} isLoading={isLoading} isStreaming={isWaiting} emptyMessage={emptyMessage} isPhone={isPhone} searchQuery={c.searchQuery} matchSet={matchSet} activeMatchLine={c.searchMatches[c.activeMatchIndex]} startIndex={startIndex} endIndex={endIndex} />
        {!c.isStickyPinned && c.parsedLines.length > 10 && (
          <button type="button" onClick={resume} className={cn('label-13 hit-44 sticky bottom-2 flex h-8 w-fit cursor-pointer items-center gap-1.5 rounded-2xl border border-gray-400 bg-background-100 px-3 font-sans font-medium text-gray-1000 hover:bg-gray-100', isPhone ? 'ml-3' : 'ml-auto mr-3')} aria-label="Resume autoscroll to bottom">
            <ArrowDown className="h-4 w-4" aria-hidden="true" />
            <span>Resume autoscroll</span>
          </button>
        )}
      </div>
      {isPhone && <LogPhoneTools {...tools} />}
    </div>
  );
}
