import { useState, useEffect, useRef, useMemo, useCallback } from 'react';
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

function findSearchMatches(parsedLines: ParsedLogLine[], query: string): number[] {
  if (!query.trim()) return [];
  const q = query.toLowerCase();
  const matches: number[] = [];
  parsedLines.forEach((line, idx) => {
    if (
      line.plainMessage.toLowerCase().includes(q) ||
      (line.timestampDesktop?.toLowerCase().includes(q) ?? false)
    ) {
      matches.push(idx);
    }
  });
  return matches;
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
}) {
  if (parsedLines.length === 0) {
    return <LogEmptyState isLoading={isLoading} isStreaming={isStreaming} emptyMessage={emptyMessage} />;
  }
  if (isPhone) {
    return (
      <div className="divide-y divide-transparent">
        {parsedLines.map((parsed, idx) => (
          <LogLineRow key={idx} lineIdx={idx} parsed={parsed} showLineNumbers={false} isPhone={true} searchQuery={searchQuery} isMatch={matchSet.has(idx)} isCurrentMatch={activeMatchLine === idx} />
        ))}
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

  const { containerHeight, setContainerHeight } = useContainerMetrics(containerRef, isFullscreen, isPhone);
  const parsedLines = useMemo(() => parseAllLogLines(logs, logTimes), [logs, logTimes]);
  const searchMatches = useMemo(() => findSearchMatches(parsedLines, searchQuery), [parsedLines, searchQuery]);

  useEffect(() => { setActiveMatchIndex(0); }, [searchQuery]);
  useEffect(() => {
    const lineIdx = searchMatches[activeMatchIndex];
    if (lineIdx === undefined || isPhone || !containerRef.current) return;
    containerRef.current.scrollTo({ top: Math.max(0, lineIdx * LINE_HEIGHT - containerHeight / 2), behavior: 'smooth' });
  }, [searchMatches, activeMatchIndex, containerHeight, isPhone]);
  useEffect(() => {
    if (isStickyPinned && containerRef.current) containerRef.current.scrollTop = containerRef.current.scrollHeight;
  }, [logs, isStickyPinned]);

  useLogViewerShortcuts(panelRef, searchInputRef, isSearchOpen, isFullscreen, setIsSearchOpen, setSearchQuery, setIsFullscreen);

  const handleScroll = useCallback(() => {
    if (!containerRef.current) return;
    const { scrollTop: st, scrollHeight, clientHeight } = containerRef.current;
    setScrollTop(st);
    setContainerHeight(clientHeight);
    setIsStickyPinned(scrollHeight - st - clientHeight < 40);
  }, [setContainerHeight]);

  return {
    panelRef, containerRef, searchInputRef, isStickyPinned, setIsStickyPinned,
    isFullscreen, setIsFullscreen, isSearchOpen, setIsSearchOpen, searchQuery, setSearchQuery,
    activeMatchIndex, setActiveMatchIndex, copied, setCopied, scrollTop, containerHeight,
    parsedLines, searchMatches, handleScroll,
  };
}

export function LogViewer({
  logs = [], isLoading = false, isStreaming = false, className,
  emptyMessage = 'No log output recorded.', onClear, showLineNumbers = true,
  logTimes = 'utc', isPhone = false,
}: LogViewerProps) {
  const c = useLogViewerController(logs, logTimes, isPhone);
  const startIndex = Math.max(0, Math.floor(c.scrollTop / LINE_HEIGHT) - OVERSCAN);
  const endIndex = Math.min(c.parsedLines.length, Math.ceil((c.scrollTop + c.containerHeight) / LINE_HEIGHT) + OVERSCAN);
  const matchSet = useMemo(() => new Set(c.searchMatches), [c.searchMatches]);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(logs.map(stripAnsi).join('\n'));
      c.setCopied(true);
      setTimeout(() => c.setCopied(false), 2000);
    } catch { /* Clipboard unavailable */ }
  };

  return (
    <div ref={c.panelRef} role="region" aria-label="Run log output" tabIndex={-1} className={cn('rounded-actr bg-actr-surface border border-actr-border flex flex-col overflow-hidden select-text focus:outline-none', c.isFullscreen ? 'fixed inset-0 z-50 rounded-none border-none bg-actr-bg h-screen w-screen' : 'h-full min-h-[280px]', className)}>
      <LogToolbar lineCount={logs.length} isStreaming={isStreaming} isPhone={isPhone} isSearchOpen={c.isSearchOpen} isFullscreen={c.isFullscreen} copied={c.copied} onToggleSearch={() => { c.setIsSearchOpen((p) => !p); if (!c.isSearchOpen) setTimeout(() => c.searchInputRef.current?.focus(), 0); }} onCopy={() => void handleCopy()} onClear={onClear} onToggleFullscreen={() => c.setIsFullscreen((p) => !p)} />
      {c.isSearchOpen && (
        <LogSearchBar inputRef={c.searchInputRef} query={c.searchQuery} matchCount={c.searchMatches.length} activeMatchIndex={c.activeMatchIndex} onChangeQuery={c.setSearchQuery} onPrev={() => c.setActiveMatchIndex((p) => (p - 1 + c.searchMatches.length) % Math.max(1, c.searchMatches.length))} onNext={() => c.setActiveMatchIndex((p) => (p + 1) % Math.max(1, c.searchMatches.length))} onClose={() => { c.setIsSearchOpen(false); c.setSearchQuery(''); c.panelRef.current?.focus(); }} />
      )}
      <div ref={c.containerRef} onScroll={c.handleScroll} className={cn('flex-1 overflow-y-auto bg-actr-surface relative select-text py-2', isPhone ? 'overflow-x-hidden' : 'overflow-x-auto')}>
        <LogViewportBody parsedLines={c.parsedLines} isLoading={isLoading} isStreaming={isStreaming} emptyMessage={emptyMessage} isPhone={isPhone} showLineNumbers={showLineNumbers} searchQuery={c.searchQuery} matchSet={matchSet} activeMatchLine={c.searchMatches[c.activeMatchIndex]} startIndex={startIndex} endIndex={endIndex} />
        {!c.isStickyPinned && logs.length > 10 && (
          <button type="button" onClick={() => { if (c.containerRef.current) { c.containerRef.current.scrollTop = c.containerRef.current.scrollHeight; c.setIsStickyPinned(true); } }} className="sticky bottom-2 ml-auto mr-3 flex items-center gap-1.5 px-3 py-1.5 rounded-full bg-actr-secondary hover:bg-actr-muted border border-actr-border-strong text-actr-fg text-[12px] leading-[16px] font-sans font-medium cursor-pointer" aria-label="Resume autoscroll to bottom">
            <ArrowDown className="w-3.5 h-3.5 text-actr-accent-text" />
            <span>Resume autoscroll</span>
          </button>
        )}
      </div>
    </div>
  );
}
