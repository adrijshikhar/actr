import React, { useState, useEffect, useRef, useMemo, useCallback } from 'react';
import {
  Search,
  ChevronUp,
  ChevronDown,
  X,
  Copy,
  Check,
  Maximize2,
  Minimize2,
  ArrowDown,
  Terminal,
  RotateCcw,
  WrapText,
  Download,
  AlertCircle,
} from 'lucide-react';
import { cn } from '@/lib/utils';
import { parseAnsiLine, stripAnsi, type AnsiSegment } from '@/lib/ansi';
import { Button } from '@/components/ui/button';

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
}

const LINE_HEIGHT = 24;
const OVERSCAN = 15;

export function LogViewer({
  logs = [],
  isLoading = false,
  isStreaming = false,
  className,
  height = 480,
  title = 'Console Output',
  emptyMessage = 'No log output recorded.',
  onClear,
  showLineNumbers = true,
}: LogViewerProps) {
  const rootRef = useRef<HTMLDivElement>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const copiedTimerRef = useRef<number | null>(null);
  const copyErrorTimerRef = useRef<number | null>(null);
  const focusTimerRef = useRef<number | null>(null);

  const [isStickyPinned, setIsStickyPinned] = useState(true);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [wrapLines, setWrapLines] = useState(false);
  const [isSearchOpen, setIsSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [activeMatchIndex, setActiveMatchIndex] = useState(0);
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState<string | null>(null);

  const [scrollTop, setScrollTop] = useState(0);
  const [containerHeight, setContainerHeight] = useState(
    typeof height === 'number' ? height : 480
  );

  // Clear timers on unmount
  useEffect(() => {
    return () => {
      if (copiedTimerRef.current !== null) window.clearTimeout(copiedTimerRef.current);
      if (copyErrorTimerRef.current !== null) window.clearTimeout(copyErrorTimerRef.current);
      if (focusTimerRef.current !== null) window.clearTimeout(focusTimerRef.current);
    };
  }, []);

  // Track container dimensions with ResizeObserver
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    if (el.clientHeight > 0) {
      setContainerHeight(el.clientHeight);
    }

    const ro = new ResizeObserver((entries) => {
      for (const entry of entries) {
        if (entry.contentRect.height > 0) {
          setContainerHeight(entry.contentRect.height);
        }
      }
    });
    ro.observe(el);

    return () => ro.disconnect();
  }, [isFullscreen, height, wrapLines]);

  const searchMatches = useMemo(() => {
    if (!searchQuery.trim()) return [];
    const query = searchQuery.toLowerCase();
    const matches: number[] = [];
    logs.forEach((rawLine, idx) => {
      if (stripAnsi(rawLine).toLowerCase().includes(query)) {
        matches.push(idx);
      }
    });
    return matches;
  }, [logs, searchQuery]);

  useEffect(() => {
    setActiveMatchIndex(0);
  }, [searchQuery]);

  useEffect(() => {
    if (searchMatches.length > 0 && searchMatches[activeMatchIndex] !== undefined) {
      const lineIdx = searchMatches[activeMatchIndex];
      const el = containerRef.current;
      if (el) {
        if (wrapLines) {
          const lineEl = el.querySelector<HTMLElement>(`#log-line-${lineIdx}`);
          lineEl?.scrollIntoView({ block: 'center', behavior: 'smooth' });
        } else {
          const targetScrollTop = Math.max(0, lineIdx * LINE_HEIGHT - containerHeight / 2);
          el.scrollTo({ top: targetScrollTop, behavior: 'smooth' });
        }
      }
    }
  }, [searchMatches, activeMatchIndex, containerHeight, wrapLines]);

  useEffect(() => {
    if (isStickyPinned && containerRef.current) {
      containerRef.current.scrollTop = containerRef.current.scrollHeight;
    }
  }, [logs, isStickyPinned]);

  const handleScroll = useCallback(() => {
    if (!containerRef.current) return;
    const { scrollTop: st, scrollHeight, clientHeight } = containerRef.current;
    setScrollTop(st);
    setContainerHeight(clientHeight);
    const atBottom = scrollHeight - st - clientHeight < 40;
    setIsStickyPinned(atBottom);
  }, []);

  const scrollToBottom = () => {
    if (containerRef.current) {
      containerRef.current.scrollTop = containerRef.current.scrollHeight;
      setIsStickyPinned(true);
    }
  };

  const openSearch = useCallback(() => {
    setIsSearchOpen(true);
    if (focusTimerRef.current !== null) window.clearTimeout(focusTimerRef.current);
    focusTimerRef.current = window.setTimeout(() => {
      searchInputRef.current?.focus();
    }, 30);
  }, []);

  // Virtual windowing calculations (used when wrapLines is false)
  const totalLines = logs.length;
  const totalHeight = totalLines * LINE_HEIGHT;
  const startIndex = wrapLines ? 0 : Math.max(0, Math.floor(scrollTop / LINE_HEIGHT) - OVERSCAN);
  const endIndex = wrapLines
    ? totalLines
    : Math.min(totalLines, Math.ceil((scrollTop + containerHeight) / LINE_HEIGHT) + OVERSCAN);

  const visibleLines = useMemo(() => {
    const result: Array<{ index: number; segments: AnsiSegment[] }> = [];
    for (let i = startIndex; i < endIndex; i++) {
      result.push({
        index: i,
        segments: parseAnsiLine(logs[i] ?? ''),
      });
    }
    return result;
  }, [startIndex, endIndex, logs]);

  const offsetY = startIndex * LINE_HEIGHT;

  // Scoped keyboard shortcuts:
  // - Cmd/Ctrl+F only when focus is inside this LogViewer
  // - '/' opens search when focus is inside this LogViewer and not in an input
  // - 'z' toggles fullscreen when not in input/select/textarea and no modal is open
  // - 'Escape' closes search or fullscreen
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const targetTag = target?.tagName?.toLowerCase();
      const isEditable =
        targetTag === 'input' ||
        targetTag === 'textarea' ||
        targetTag === 'select' ||
        Boolean(target?.isContentEditable);
      const isInsideViewer = Boolean(
        rootRef.current && target && rootRef.current.contains(target)
      );
      const hasOpenModal = Boolean(document.querySelector('[aria-modal="true"]'));

      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'f') {
        if (isInsideViewer || isFullscreen) {
          e.preventDefault();
          openSearch();
        }
        return;
      }

      if (e.key === '/' && !isEditable && !e.metaKey && !e.ctrlKey && !hasOpenModal) {
        if (isInsideViewer || isFullscreen) {
          e.preventDefault();
          openSearch();
        }
        return;
      }

      if (e.key === 'Escape') {
        if (isSearchOpen) {
          e.preventDefault();
          setIsSearchOpen(false);
          setSearchQuery('');
        } else if (isFullscreen) {
          e.preventDefault();
          setIsFullscreen(false);
        }
        return;
      }

      if (
        e.key === 'z' &&
        !isEditable &&
        !e.metaKey &&
        !e.ctrlKey &&
        !e.altKey &&
        !hasOpenModal
      ) {
        e.preventDefault();
        setIsFullscreen((prev) => !prev);
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [isSearchOpen, isFullscreen, openSearch]);

  const handleNextMatch = () => {
    if (searchMatches.length === 0) return;
    setActiveMatchIndex((prev) => (prev + 1) % searchMatches.length);
  };

  const handlePrevMatch = () => {
    if (searchMatches.length === 0) return;
    setActiveMatchIndex((prev) => (prev - 1 + searchMatches.length) % searchMatches.length);
  };

  const handleCopy = async () => {
    const cleanText = logs.map(stripAnsi).join('\n');
    setCopyError(null);
    let succeeded = false;

    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      try {
        await navigator.clipboard.writeText(cleanText);
        succeeded = true;
      } catch {
        succeeded = false;
      }
    }

    if (!succeeded) {
      try {
        const textarea = document.createElement('textarea');
        textarea.value = cleanText;
        textarea.setAttribute('readonly', '');
        textarea.className = 'fixed -left-[9999px] top-0 opacity-0';
        document.body.appendChild(textarea);
        textarea.select();
        succeeded = document.execCommand('copy');
        document.body.removeChild(textarea);
      } catch {
        succeeded = false;
      }
    }

    if (succeeded) {
      setCopied(true);
      if (copiedTimerRef.current !== null) window.clearTimeout(copiedTimerRef.current);
      copiedTimerRef.current = window.setTimeout(() => setCopied(false), 2000);
    } else {
      setCopyError('Clipboard unavailable');
      if (copyErrorTimerRef.current !== null) window.clearTimeout(copyErrorTimerRef.current);
      copyErrorTimerRef.current = window.setTimeout(() => setCopyError(null), 3500);
    }
  };

  const handleDownload = () => {
    if (logs.length === 0) return;
    const cleanText = logs.map(stripAnsi).join('\n');
    const blob = new Blob([cleanText], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    const safeName = title.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'actr-logs';
    a.href = url;
    a.download = `${safeName}.log`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  };

  const renderHighlightedText = (seg: AnsiSegment, query: string) => {
    if (!query.trim()) {
      return (
        <span className={seg.className} style={seg.style}>
          {seg.text}
        </span>
      );
    }

    const lowerText = seg.text.toLowerCase();
    const lowerQuery = query.toLowerCase();
    const parts: React.ReactNode[] = [];
    let start = 0;
    let idx = lowerText.indexOf(lowerQuery, start);

    while (idx !== -1) {
      if (idx > start) {
        parts.push(
          <span key={`txt-${start}`} className={seg.className} style={seg.style}>
            {seg.text.substring(start, idx)}
          </span>
        );
      }
      parts.push(
        <mark
          key={`mark-${idx}`}
          className="bg-status-warn-bg text-status-warn font-semibold rounded px-0.5 border border-status-warn/50"
        >
          {seg.text.substring(idx, idx + query.length)}
        </mark>
      );
      start = idx + query.length;
      idx = lowerText.indexOf(lowerQuery, start);
    }

    if (start < seg.text.length) {
      parts.push(
        <span key={`txt-${start}`} className={seg.className} style={seg.style}>
          {seg.text.substring(start)}
        </span>
      );
    }

    return parts;
  };

  const resolvedHeight = typeof height === 'number' ? `${height}px` : height;

  return (
    <div
      ref={rootRef}
      tabIndex={-1}
      style={
        !isFullscreen
          ? ({ '--log-viewer-height': resolvedHeight } as React.CSSProperties)
          : undefined
      }
      className={cn(
        'rounded-geist bg-surface-1 border border-border flex flex-col overflow-hidden font-mono select-text transition-colors duration-150 focus:outline-none',
        isFullscreen
          ? 'fixed inset-0 z-50 rounded-none border-none bg-background h-screen w-screen p-4'
          : 'h-[var(--log-viewer-height,480px)]',
        className
      )}
    >
      {/* Top Console Toolbar */}
      <div className="h-10 px-3 bg-surface-2 border-b border-border flex items-center justify-between gap-2 flex-shrink-0 select-none">
        <div className="flex items-center gap-2 min-w-0">
          <Terminal className="w-3.5 h-3.5 text-accent-foreground flex-shrink-0" />
          <span className="text-[12px] font-semibold text-foreground tracking-tight truncate">
            {title}
          </span>
          {isStreaming && (
            <span className="flex items-center gap-1.5 ml-1 text-[11px] text-status-ok flex-shrink-0">
              <span className="w-1.5 h-1.5 rounded-full bg-status-ok animate-pulse" />
              Live
            </span>
          )}
          <span className="text-[11px] text-muted-foreground tabular-nums flex-shrink-0">
            ({logs.length.toLocaleString()} line{logs.length === 1 ? '' : 's'})
          </span>
        </div>

        {/* Action Controls */}
        <div className="flex items-center gap-1 flex-shrink-0">
          {copyError && (
            <span
              role="alert"
              className="inline-flex items-center gap-1 text-[11px] text-status-err px-1.5"
            >
              <AlertCircle className="w-3 h-3" />
              <span className="hidden sm:inline">{copyError}</span>
            </span>
          )}

          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => {
              if (isSearchOpen) {
                setIsSearchOpen(false);
                setSearchQuery('');
              } else {
                openSearch();
              }
            }}
            className={cn(
              'h-7 px-2 text-xs',
              isSearchOpen && 'bg-selection text-accent-foreground'
            )}
            title="Search logs (Cmd+F or /)"
            aria-label="Search logs"
          >
            <Search className="w-3.5 h-3.5" />
          </Button>

          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setWrapLines((prev) => !prev)}
            className={cn(
              'h-7 px-2 text-xs',
              wrapLines && 'bg-selection text-accent-foreground'
            )}
            title={wrapLines ? 'Disable line wrap' : 'Wrap long lines'}
            aria-label={wrapLines ? 'Disable line wrap' : 'Enable line wrap'}
            aria-pressed={wrapLines}
          >
            <WrapText className="w-3.5 h-3.5" />
          </Button>

          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={handleCopy}
            disabled={logs.length === 0}
            className="h-7 px-2 text-xs gap-1"
            title="Copy all logs"
            aria-label="Copy logs to clipboard"
          >
            {copied ? (
              <>
                <Check className="w-3.5 h-3.5 text-status-ok" />
                <span className="text-[11px] text-status-ok hidden sm:inline">Copied</span>
              </>
            ) : (
              <>
                <Copy className="w-3.5 h-3.5" />
                <span className="text-[11px] hidden sm:inline">Copy</span>
              </>
            )}
          </Button>

          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={handleDownload}
            disabled={logs.length === 0}
            className="h-7 px-2 text-xs"
            title="Download log file"
            aria-label="Download log file"
          >
            <Download className="w-3.5 h-3.5" />
          </Button>

          {onClear && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={onClear}
              disabled={logs.length === 0}
              className="h-7 px-2 text-xs"
              title="Clear output"
              aria-label="Clear log output"
            >
              <RotateCcw className="w-3.5 h-3.5" />
            </Button>
          )}

          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setIsFullscreen((prev) => !prev)}
            className="h-7 px-2 text-xs"
            title={isFullscreen ? 'Exit full screen (z / Esc)' : 'Full screen (z)'}
            aria-label={isFullscreen ? 'Exit full screen' : 'Full screen'}
          >
            {isFullscreen ? (
              <Minimize2 className="w-3.5 h-3.5" />
            ) : (
              <Maximize2 className="w-3.5 h-3.5" />
            )}
          </Button>
        </div>
      </div>

      {/* Embedded Search Bar */}
      {isSearchOpen && (
        <div className="h-9 px-3 bg-surface-1 border-b border-border flex items-center justify-between gap-2 flex-shrink-0">
          <div className="flex items-center gap-2 flex-1 min-w-0">
            <Search className="w-3.5 h-3.5 text-muted-foreground flex-shrink-0" />
            <input
              ref={searchInputRef}
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  if (e.shiftKey) {
                    handlePrevMatch();
                  } else {
                    handleNextMatch();
                  }
                }
              }}
              aria-label="Filter or search in console output"
              placeholder="Filter or search in console output..."
              className="bg-transparent text-[12px] text-foreground placeholder:text-muted-foreground focus:outline-none w-full"
            />
          </div>

          <div className="flex items-center gap-2 flex-shrink-0">
            <span className="text-[11px] text-muted-foreground font-mono tabular-nums">
              {searchQuery.trim()
                ? searchMatches.length > 0
                  ? `${activeMatchIndex + 1} of ${searchMatches.length}`
                  : 'No matches'
                : ''}
            </span>

            <div className="flex items-center gap-0.5">
              <Button
                type="button"
                variant="ghost"
                size="icon"
                onClick={handlePrevMatch}
                disabled={searchMatches.length === 0}
                className="h-6 w-6"
                title="Previous match (Shift+Enter)"
                aria-label="Previous match"
              >
                <ChevronUp className="w-3.5 h-3.5" />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                onClick={handleNextMatch}
                disabled={searchMatches.length === 0}
                className="h-6 w-6"
                title="Next match (Enter)"
                aria-label="Next match"
              >
                <ChevronDown className="w-3.5 h-3.5" />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                onClick={() => {
                  setIsSearchOpen(false);
                  setSearchQuery('');
                }}
                className="h-6 w-6 ml-1"
                title="Close search (Esc)"
                aria-label="Close search"
              >
                <X className="w-3.5 h-3.5" />
              </Button>
            </div>
          </div>
        </div>
      )}

      {/* Main Console Lines Body */}
      <div
        ref={containerRef}
        onScroll={handleScroll}
        className="flex-1 overflow-y-auto overflow-x-auto p-3 text-[12px] font-mono bg-background relative select-text"
      >
        {logs.length === 0 ? (
          <div className="h-full min-h-[160px] flex flex-col items-center justify-center text-center text-muted-foreground space-y-2 select-none">
            {isLoading ? (
              <>
                <div className="w-5 h-5 border-2 border-border border-t-accent-brand rounded-full animate-spin" />
                <p className="text-[12px] text-foreground-secondary font-medium">
                  Loading console stream...
                </p>
              </>
            ) : isStreaming ? (
              <>
                <div className="w-2 h-2 rounded-full bg-status-ok animate-ping" />
                <p className="text-[12px] text-foreground-secondary font-medium">
                  Waiting for runner process output...
                </p>
                <p className="text-[11px] text-muted-foreground">
                  Logs will stream into this console automatically.
                </p>
              </>
            ) : (
              <>
                <Terminal className="w-8 h-8 text-border-strong" />
                <p className="text-[12px] text-foreground-secondary">{emptyMessage}</p>
              </>
            )}
          </div>
        ) : wrapLines ? (
          <div className="font-mono text-[12px] w-full space-y-0.5">
            {visibleLines.map(({ index: lineIdx, segments }) => {
              const isMatch = searchMatches.includes(lineIdx);
              const isCurrentMatch =
                searchMatches.length > 0 && searchMatches[activeMatchIndex] === lineIdx;

              return (
                <div
                  key={lineIdx}
                  id={`log-line-${lineIdx}`}
                  className={cn(
                    'flex items-start leading-6 hover:bg-surface-2/60 transition-colors duration-75',
                    isCurrentMatch && 'bg-status-warn-bg/70',
                    isMatch && !isCurrentMatch && 'bg-status-warn-bg/30'
                  )}
                >
                  {showLineNumbers && (
                    <div className="select-none text-right pr-3 pl-1 text-[11px] tabular-nums text-muted-foreground w-12 flex-shrink-0 border-r border-border/50 leading-6">
                      {lineIdx + 1}
                    </div>
                  )}
                  <div className="pl-3 pr-2 whitespace-pre-wrap break-all flex-1 font-mono text-foreground leading-6">
                    {segments.map((seg, segIdx) => (
                      <React.Fragment key={segIdx}>
                        {renderHighlightedText(seg, searchQuery)}
                      </React.Fragment>
                    ))}
                  </div>
                </div>
              );
            })}
          </div>
        ) : (
          <div
            style={{ height: totalHeight }}
            className="font-mono text-[12px] relative w-full min-w-max"
          >
            <div
              style={{ transform: `translateY(${offsetY}px)` }}
              className="absolute inset-x-0 top-0"
            >
              {visibleLines.map(({ index: lineIdx, segments }) => {
                const isMatch = searchMatches.includes(lineIdx);
                const isCurrentMatch =
                  searchMatches.length > 0 && searchMatches[activeMatchIndex] === lineIdx;

                return (
                  <div
                    key={lineIdx}
                    id={`log-line-${lineIdx}`}
                    className={cn(
                      'h-6 leading-6 flex items-center hover:bg-surface-2/60 transition-colors duration-75',
                      isCurrentMatch && 'bg-status-warn-bg/70',
                      isMatch && !isCurrentMatch && 'bg-status-warn-bg/30'
                    )}
                  >
                    {showLineNumbers && (
                      <div className="select-none text-right pr-3 pl-1 text-[11px] tabular-nums text-muted-foreground w-12 flex-shrink-0 border-r border-border/50 h-full flex items-center justify-end">
                        {lineIdx + 1}
                      </div>
                    )}

                    <div className="pl-3 pr-2 whitespace-pre flex-1 font-mono text-foreground flex items-center">
                      {segments.map((seg, segIdx) => (
                        <React.Fragment key={segIdx}>
                          {renderHighlightedText(seg, searchQuery)}
                        </React.Fragment>
                      ))}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        )}

        {/* Floating Autoscroll Resume Button */}
        {!isStickyPinned && logs.length > 10 && (
          <button
            type="button"
            onClick={scrollToBottom}
            className="sticky bottom-2 ml-auto mr-2 flex items-center gap-1.5 px-3 py-1.5 rounded-full bg-surface-2/95 hover:bg-surface-3 border border-border-strong text-foreground text-[11px] font-sans font-medium shadow-xl backdrop-blur transition-colors cursor-pointer group"
            aria-label="Resume autoscroll to bottom"
          >
            <ArrowDown className="w-3.5 h-3.5 text-accent-foreground transition-transform duration-150 group-hover:translate-y-0.5" />
            <span>Resume autoscroll</span>
          </button>
        )}
      </div>
    </div>
  );
}
