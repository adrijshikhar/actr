import React, { useEffect } from 'react';
import {
  Search,
  ChevronUp,
  ChevronDown,
  X,
  Copy,
  Check,
  Maximize2,
  Minimize2,
  Terminal,
  RotateCcw,
  LoaderCircle,
} from 'lucide-react';
import { cn } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import type { ParsedLogLine } from './log-lines';

export function renderHighlightedText(text: string, query: string, style?: React.CSSProperties) {
  if (!query.trim()) return <span style={style}>{text}</span>;
  const lowerText = text.toLowerCase();
  const lowerQuery = query.toLowerCase();
  const parts: React.ReactNode[] = [];
  let start = 0;
  let idx = lowerText.indexOf(lowerQuery, start);

  while (idx !== -1) {
    if (idx > start) {
      parts.push(<span key={`txt-${start}`} style={style}>{text.substring(start, idx)}</span>);
    }
    parts.push(
      <mark
        key={`mark-${idx}`}
        className="bg-actr-warn-bg text-actr-warn font-semibold rounded-actr-sm px-0.5 border border-actr-warn-line"
      >
        {text.substring(idx, idx + query.length)}
      </mark>
    );
    start = idx + query.length;
    idx = lowerText.indexOf(lowerQuery, start);
  }
  if (start < text.length) {
    parts.push(<span key={`txt-${start}`} style={style}>{text.substring(start)}</span>);
  }
  return parts;
}

export interface LogToolbarProps {
  lineCount: number;
  isStreaming: boolean;
  isPhone: boolean;
  isSearchOpen: boolean;
  isFullscreen: boolean;
  copied: boolean;
  onToggleSearch: () => void;
  onCopy: () => void;
  onClear?: () => void;
  onToggleFullscreen: () => void;
}

function ToolbarTitle({ lineCount, isStreaming, isPhone }: { lineCount: number; isStreaming: boolean; isPhone: boolean }) {
  return (
    <div className="flex items-center gap-2.5 min-w-0">
      {isPhone && <span className="text-[15px] leading-[22px] font-semibold text-actr-heading">Log</span>}
      {isStreaming && (
        <span className="inline-flex items-center gap-1.5 text-[10px] leading-[15px] font-medium text-actr-ok">
          <span className="w-1.5 h-1.5 rounded-full bg-actr-ok animate-pulse" aria-hidden="true" />
          Live
        </span>
      )}
      {!isPhone && (
        <span className="text-[12px] leading-[16px] text-actr-muted-text tabular-nums">
          {lineCount} {lineCount === 1 ? 'line' : 'lines'}
        </span>
      )}
    </div>
  );
}

function CopyButton({ copied, isPhone, disabled, onCopy }: { copied: boolean; isPhone: boolean; disabled: boolean; onCopy: () => void }) {
  return (
    <Button
      variant="ghost"
      size={isPhone ? 'icon-phone' : 'default'}
      onClick={onCopy}
      disabled={disabled}
      className={cn(!isPhone && 'px-2.5')}
      title="Copy all logs"
      aria-label="Copy logs to clipboard"
    >
      {copied ? <Check className="w-4 h-4 text-actr-ok" /> : <Copy className="w-4 h-4" />}
      {!isPhone && <span className={cn(copied && 'text-actr-ok')}>{copied ? 'Copied' : 'Copy'}</span>}
    </Button>
  );
}

export function LogToolbar({
  lineCount, isStreaming, isPhone, isSearchOpen, isFullscreen, copied,
  onToggleSearch, onCopy, onClear, onToggleFullscreen,
}: LogToolbarProps) {
  const iconSize = isPhone ? 'icon-phone' : 'icon';
  return (
    <div className={cn('px-3 bg-actr-secondary border-b border-actr-border flex items-center justify-between flex-shrink-0 select-none font-sans', isPhone ? 'h-12' : 'h-10')}>
      <ToolbarTitle lineCount={lineCount} isStreaming={isStreaming} isPhone={isPhone} />
      <div className="flex items-center gap-1">
        <Button variant="ghost" size={iconSize} onClick={onToggleSearch} className={cn(isSearchOpen && 'bg-actr-muted text-actr-fg')} title="Search logs (Cmd/Ctrl+F)" aria-label="Search logs">
          <Search className="w-4 h-4" />
        </Button>
        <CopyButton copied={copied} isPhone={isPhone} disabled={lineCount === 0} onCopy={onCopy} />
        {onClear && (
          <Button variant="ghost" size={iconSize} onClick={onClear} disabled={lineCount === 0} title="Clear output" aria-label="Clear log output">
            <RotateCcw className="w-4 h-4" />
          </Button>
        )}
        <Button variant="ghost" size={iconSize} onClick={onToggleFullscreen} title={isFullscreen ? 'Exit full screen (Z / Esc)' : 'Full screen (Z)'} aria-label={isFullscreen ? 'Exit full screen' : 'Full screen'}>
          {isFullscreen ? <Minimize2 className="w-4 h-4" /> : <Maximize2 className="w-4 h-4" />}
        </Button>
      </div>
    </div>
  );
}

export interface LogSearchBarProps {
  inputRef: React.RefObject<HTMLInputElement | null>;
  query: string;
  matchCount: number;
  activeMatchIndex: number;
  onChangeQuery: (value: string) => void;
  onPrev: () => void;
  onNext: () => void;
  onClose: () => void;
}

export function LogSearchBar({
  inputRef, query, matchCount, activeMatchIndex, onChangeQuery, onPrev, onNext, onClose,
}: LogSearchBarProps) {
  const matchLabel = query.trim() ? (matchCount > 0 ? `${activeMatchIndex + 1} of ${matchCount}` : 'No matches') : '';
  return (
    <div className="min-h-11 md:min-h-9 px-3 bg-actr-surface border-b border-actr-border flex items-center justify-between gap-2 flex-shrink-0 font-sans">
      <div className="flex items-center gap-2 flex-1 min-w-0">
        <Search className="w-3.5 h-3.5 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
        <input
          ref={inputRef}
          type="text"
          value={query}
          onChange={(e) => onChangeQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') { e.preventDefault(); if (e.shiftKey) onPrev(); else onNext(); }
          }}
          placeholder="Search logs..."
          aria-label="Search logs input"
          className="bg-transparent text-[12px] leading-[16px] text-actr-fg placeholder:text-actr-muted-text focus:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent w-full"
        />
      </div>
      <div className="flex items-center gap-1.5 flex-shrink-0">
        {matchLabel && <span className="text-[11px] text-actr-muted-text tabular-nums">{matchLabel}</span>}
        <Button variant="ghost" size="icon" onClick={onPrev} disabled={matchCount === 0} className="h-11 w-11 md:h-8 md:w-8" aria-label="Previous match"><ChevronUp className="w-3.5 h-3.5" /></Button>
        <Button variant="ghost" size="icon" onClick={onNext} disabled={matchCount === 0} className="h-11 w-11 md:h-8 md:w-8" aria-label="Next match"><ChevronDown className="w-3.5 h-3.5" /></Button>
        <Button variant="ghost" size="icon" onClick={onClose} className="h-11 w-11 md:h-8 md:w-8" aria-label="Close search"><X className="w-3.5 h-3.5" /></Button>
      </div>
    </div>
  );
}

export function LogEmptyState({ isLoading, isStreaming, emptyMessage }: { isLoading: boolean; isStreaming: boolean; emptyMessage: string }) {
  return (
    <div className="h-full min-h-[160px] flex flex-col items-center justify-center text-center text-actr-muted-text space-y-2 select-none font-sans">
      {isLoading ? (
        <><LoaderCircle className="w-5 h-5 animate-spin text-actr-accent-text" aria-hidden="true" /><p className="text-[12px] leading-[16px]">Loading logs...</p></>
      ) : isStreaming ? (
        <><span className="w-2 h-2 rounded-full bg-actr-ok-solid animate-ping" aria-hidden="true" /><p className="text-[12px] leading-[16px] text-actr-fg font-medium">Waiting for runner process output...</p></>
      ) : (
        <><Terminal className="w-7 h-7 text-actr-border-strong" aria-hidden="true" /><p className="text-[12px] leading-[16px]">{emptyMessage}</p></>
      )}
    </div>
  );
}

export interface LogLineRowProps {
  lineIdx: number;
  parsed: ParsedLogLine;
  showLineNumbers: boolean;
  isPhone: boolean;
  searchQuery: string;
  isMatch: boolean;
  isCurrentMatch: boolean;
}

export function LogLineRow({ lineIdx, parsed, showLineNumbers, isPhone, searchQuery, isMatch, isCurrentMatch }: LogLineRowProps) {
  const isError = parsed.kind === 'error';
  const rowTone = isCurrentMatch ? 'bg-actr-warn-bg' : isError ? 'bg-actr-err-bg' : isMatch ? 'bg-actr-warn-bg/50' : 'hover:bg-actr-secondary';
  const msgTone = isError ? 'text-actr-err font-semibold' : parsed.kind === 'group' ? 'text-actr-accent-text font-semibold' : parsed.kind === 'success' ? 'text-actr-ok' : 'text-actr-fg';
  const timestamp = isPhone ? parsed.timestampPhone : parsed.timestampDesktop;

  return (
    <div id={`log-line-${lineIdx}`} className={cn('flex transition-colors duration-75 text-[12px] font-mono', isPhone ? 'items-start py-0.5 px-3 leading-[18px]' : 'h-5 leading-5 items-center pr-3', rowTone)}>
      {!isPhone && showLineNumbers && (
        <div className="select-none text-right pr-3 text-[11px] text-actr-chart-axis w-10 flex-shrink-0 tabular-nums">{lineIdx + 1}</div>
      )}
      <div className={cn('flex-1 min-w-0 font-mono', isPhone ? 'whitespace-pre-wrap break-words' : 'whitespace-pre flex items-center', msgTone)}>
        {timestamp && <span className="text-actr-chart-axis mr-2 font-normal tabular-nums flex-shrink-0">{timestamp}</span>}
        <span>
          {parsed.segments.map((seg, segIdx) => (
            <React.Fragment key={segIdx}>{renderHighlightedText(seg.text, searchQuery, isError ? undefined : seg.style)}</React.Fragment>
          ))}
        </span>
      </div>
    </div>
  );
}

export function useLogViewerShortcuts(
  panelRef: React.RefObject<HTMLDivElement | null>,
  searchInputRef: React.RefObject<HTMLInputElement | null>,
  isSearchOpen: boolean,
  isFullscreen: boolean,
  setIsSearchOpen: React.Dispatch<React.SetStateAction<boolean>>,
  setSearchQuery: React.Dispatch<React.SetStateAction<string>>,
  setIsFullscreen: React.Dispatch<React.SetStateAction<boolean>>
) {
  useEffect(() => {
    let focusTimer: ReturnType<typeof setTimeout> | undefined;
    const handleKeyDown = (e: KeyboardEvent) => {
      if (document.querySelector('[role="dialog"][data-state="open"]')) return;
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName?.toLowerCase();
      const isInput = tag === 'input' || tag === 'textarea' || tag === 'select' || Boolean(target?.isContentEditable);
      const focusInsidePanel = Boolean(panelRef.current?.contains(document.activeElement)) || Boolean(target && panelRef.current?.contains(target));

      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'f') {
        if (!focusInsidePanel) return;
        e.preventDefault();
        setIsSearchOpen(true);
        if (focusTimer) clearTimeout(focusTimer);
        focusTimer = setTimeout(() => searchInputRef.current?.focus(), 0);
        return;
      }
      if (e.key === 'Escape') {
        if (isSearchOpen) { e.preventDefault(); setIsSearchOpen(false); setSearchQuery(''); panelRef.current?.focus(); }
        else if (isFullscreen) { e.preventDefault(); setIsFullscreen(false); }
        return;
      }
      if (e.key.toLowerCase() === 'z' && focusInsidePanel && !isInput && !e.metaKey && !e.ctrlKey && !e.altKey) {
        e.preventDefault();
        setIsFullscreen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => { window.removeEventListener('keydown', handleKeyDown); if (focusTimer) clearTimeout(focusTimer); };
  }, [panelRef, searchInputRef, isSearchOpen, isFullscreen, setIsSearchOpen, setSearchQuery, setIsFullscreen]);
}
