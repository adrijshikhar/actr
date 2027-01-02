import { useState, useEffect, useLayoutEffect, useRef, useMemo, useCallback } from 'react';
import { ArrowDown } from 'lucide-react';
import type { LogTimeMode } from '@/lib/format';
import { cn } from '@/lib/utils';
import { parseLogLine, stripAnsi, type ParsedLogLine } from '@/views/run-detail/log-lines';
import {
  LogEmptyState,
  LogLineRow,
  LogSearchBar,
  LogToolbar,
  useLogViewerShortcuts,
} from '@/views/run-detail/LogViewerParts';

export { stripAnsi };

export interface LogViewerProps {
  logs: string[];
  isLoading?: boolean;
  isStreaming?: boolean;
  isWaiting?: boolean;
  className?: string;
  height?: string | number;
  title?: string;
  emptyMessage?: string;
  onClear?: () => void;
  showLineNumbers?: boolean;
  logTimes?: LogTimeMode;
  isPhone?: boolean;
}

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

function findSearchMatches(parsedLines: ParsedLogLine[], query: string, isPhone: boolean): number[] {
  if (!query.trim()) return [];
  const q = query.toLowerCase();
  const matches: number[] = [];
  parsedLines.forEach((line, idx) => {
    if (
      line.plainMessage.toLowerCase().includes(q) ||
      ((isPhone ? line.timestampPhone : line.timestampDesktop)?.toLowerCase().includes(q) ?? false)
    ) {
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
  showLineNumbers,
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
  showLineNumbers: boolean;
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
        {start > 0 && <button className="p-3 text-actr-accent-text" onClick={() => setPhonePage((p) => p + 1)}>Earlier lines</button>}
        {phonePage > 0 && <button className="p-3 text-actr-accent-text" onClick={() => setPhonePage((p) => p - 1)}>Later lines</button>}
        {parsedLines.slice(start, end).map((parsed, offset) => {
          const idx = start + offset;
          return <LogLineRow key={idx} lineIdx={idx} parsed={parsed} showLineNumbers={false} isPhone={true} searchQuery={searchQuery} isMatch={matchSet.has(idx)} isCurrentMatch={activeMatchLine === idx} />;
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
            <LogLineRow key={idx} lineIdx={idx} parsed={parsed} showLineNumbers={showLineNumbers} isPhone={false} searchQuery={searchQuery} isMatch={matchSet.has(idx)} isCurrentMatch={activeMatchLine === idx} />
          );
        })}
      </div>
    </div>
  );
}

function useLogViewerController(logs: string[], logTimes: LogTimeMode, isPhone: boolean) {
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

  const { containerHeight, setContainerHeight } = useContainerMetrics(containerRef, isFullscreen, isPhone);
  const parsedLines = useMemo(() => parseAllLogLines(logs, logTimes), [logs, logTimes]);
  const searchMatches = useMemo(() => findSearchMatches(parsedLines, searchQuery, isPhone), [parsedLines, searchQuery, isPhone]);

  useEffect(() => { setActiveMatchIndex(0); }, [searchQuery]);
  useEffect(() => { setPhonePage((page) => Math.min(page, Math.max(0, Math.ceil(parsedLines.length / 500) - 1))); }, [parsedLines.length]);
  const activeMatchLine = searchMatches[activeMatchIndex];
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
  logs = [], isLoading = false, isStreaming = false, isWaiting = isStreaming, className,
  emptyMessage = 'No log output recorded.', onClear, showLineNumbers = true,
  logTimes = 'utc', isPhone = false,
}: LogViewerProps) {
  const c = useLogViewerController(logs, logTimes, isPhone);
  const startIndex = Math.max(0, Math.floor(c.scrollTop / LINE_HEIGHT) - OVERSCAN);
  const endIndex = Math.min(c.parsedLines.length, Math.ceil((c.scrollTop + c.containerHeight) / LINE_HEIGHT) + OVERSCAN);
  const copyTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const focusTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => { if (copyTimer.current) clearTimeout(copyTimer.current); if (focusTimer.current) clearTimeout(focusTimer.current); }, []);
  const matchSet = useMemo(() => new Set(c.searchMatches), [c.searchMatches]);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(logs.map(stripAnsi).join('\n'));
      c.setCopied(true);
      if (copyTimer.current) clearTimeout(copyTimer.current);
      copyTimer.current = setTimeout(() => c.setCopied(false), 2000);
    } catch { /* Clipboard unavailable */ }
  };

  return (
    <div ref={c.panelRef} role="region" aria-label="Run log output" tabIndex={-1} className={cn('rounded-actr bg-actr-surface border border-actr-border flex flex-col overflow-hidden select-text focus:outline-none', c.isFullscreen ? 'fixed inset-0 z-50 rounded-none border-none bg-actr-bg h-screen w-screen' : 'h-full min-h-[280px]', className)}>
      <LogToolbar lineCount={logs.length} isStreaming={isStreaming} isPhone={isPhone} isSearchOpen={c.isSearchOpen} isFullscreen={c.isFullscreen} copied={c.copied} onToggleSearch={() => { c.setIsSearchOpen((p) => !p); if (c.isSearchOpen) c.setSearchQuery(''); if (focusTimer.current) clearTimeout(focusTimer.current); if (!c.isSearchOpen) focusTimer.current = setTimeout(() => c.searchInputRef.current?.focus(), 0); }} onCopy={() => void handleCopy()} onClear={onClear} onToggleFullscreen={() => c.setIsFullscreen((p) => !p)} />
      {c.isSearchOpen && (
        <LogSearchBar inputRef={c.searchInputRef} query={c.searchQuery} matchCount={c.searchMatches.length} activeMatchIndex={c.activeMatchIndex} onChangeQuery={c.setSearchQuery} onPrev={() => c.setActiveMatchIndex((p) => (p - 1 + c.searchMatches.length) % Math.max(1, c.searchMatches.length))} onNext={() => c.setActiveMatchIndex((p) => (p + 1) % Math.max(1, c.searchMatches.length))} onClose={() => { c.setIsSearchOpen(false); c.setSearchQuery(''); c.panelRef.current?.focus(); }} />
      )}
      <div ref={c.containerRef} onScroll={c.handleScroll} className={cn('flex-1 overflow-y-auto bg-actr-surface relative select-text py-2', isPhone ? 'overflow-x-hidden' : 'overflow-x-auto')}>
        <LogViewportBody phonePage={c.phonePage} setPhonePage={c.setPhonePage} parsedLines={c.parsedLines} isLoading={isLoading} isStreaming={isWaiting} emptyMessage={emptyMessage} isPhone={isPhone} showLineNumbers={showLineNumbers} searchQuery={c.searchQuery} matchSet={matchSet} activeMatchLine={c.searchMatches[c.activeMatchIndex]} startIndex={startIndex} endIndex={endIndex} />
        {!c.isStickyPinned && logs.length > 10 && (
          <button type="button" onClick={() => { if (c.containerRef.current) { c.containerRef.current.scrollTop = c.containerRef.current.scrollHeight; c.setIsStickyPinned(true); } }} className="sticky bottom-2 ml-auto mr-3 flex items-center gap-1.5 px-3 py-1.5 rounded-full bg-actr-secondary hover:bg-actr-muted border border-actr-border-strong text-actr-fg text-[12px] leading-[16px] font-sans font-medium cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent" aria-label="Resume autoscroll to bottom">
            <ArrowDown className="w-3.5 h-3.5 text-actr-accent-text" />
            <span>Resume autoscroll</span>
          </button>
        )}
      </div>
    </div>
  );
}
