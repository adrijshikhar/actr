import React, { useEffect } from 'react';
import { ChevronDown, ChevronUp, LoaderCircle, Search, Terminal, X } from 'lucide-react';
import { cn } from '@/lib/utils';
import { IconButton } from '@/components/ui/button';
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
        className="rounded bg-amber-300 text-gray-1000"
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

export interface LogSearchBarProps {
  inputRef: React.RefObject<HTMLInputElement | null>;
  isPhone: boolean;
  query: string;
  matchCount: number;
  activeMatchIndex: number;
  onChangeQuery: (value: string) => void;
  onPrev: () => void;
  onNext: () => void;
  onClose: () => void;
}

export function LogSearchBar({
  inputRef, isPhone, query, matchCount, activeMatchIndex, onChangeQuery, onPrev, onNext, onClose,
}: LogSearchBarProps) {
  const matchLabel = query.trim() ? (matchCount > 0 ? `${activeMatchIndex + 1} of ${matchCount}` : 'No matches') : '';
  const button = { variant: 'tertiary', size: isPhone ? 'phone' : 'default' } as const;
  return (
    <div className="flex h-12 flex-shrink-0 items-center justify-between gap-2 border-b pl-4 pr-2 font-sans">
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <Search className="h-4 w-4 flex-shrink-0 text-gray-900" aria-hidden="true" />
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
          className={cn('w-full min-w-0 bg-transparent text-gray-1000 placeholder:text-gray-900', isPhone ? 'copy-16' : 'copy-14')}
        />
      </div>
      <div className="flex flex-shrink-0 items-center gap-1">
        {matchLabel && <span className="label-12 tabular-nums text-gray-900">{matchLabel}</span>}
        <IconButton {...button} label="Previous match" icon={ChevronUp} onClick={onPrev} disabled={matchCount === 0} />
        <IconButton {...button} label="Next match" icon={ChevronDown} onClick={onNext} disabled={matchCount === 0} />
        <IconButton {...button} label="Close search" icon={X} onClick={onClose} />
      </div>
    </div>
  );
}

export function LogEmptyState({ isLoading, isStreaming, emptyMessage }: { isLoading: boolean; isStreaming: boolean; emptyMessage: string }) {
  return (
    <div className="copy-14 flex h-full min-h-[160px] select-none flex-col items-center justify-center gap-2 px-4 text-center font-sans text-gray-900">
      {isLoading ? (
        <><LoaderCircle className="h-5 w-5 animate-spin" aria-hidden="true" /><p>Loading logs...</p></>
      ) : isStreaming ? (
        <><span className="h-2 w-2 rounded-full bg-green-700" aria-hidden="true" /><p>Waiting for runner process output...</p></>
      ) : (
        <><Terminal className="h-5 w-5" aria-hidden="true" /><p>{emptyMessage}</p></>
      )}
    </div>
  );
}

export interface LogLineRowProps {
  lineIdx: number;
  parsed: ParsedLogLine;
  isPhone: boolean;
  searchQuery: string;
  isMatch: boolean;
  isCurrentMatch: boolean;
}

function rowTone(isError: boolean, isMatch: boolean, isCurrentMatch: boolean): string {
  if (isCurrentMatch) return 'bg-amber-200';
  if (isError) return 'bg-red-200';
  return isMatch ? 'bg-amber-100' : 'hover:bg-gray-100';
}

function LineMessage({ parsed, searchQuery }: { parsed: ParsedLogLine; searchQuery: string }) {
  const isError = parsed.kind === 'error';
  return (
    <span>
      {parsed.segments.map((seg, index) => (
        <React.Fragment key={index}>{renderHighlightedText(seg.text, searchQuery, isError ? undefined : seg.style)}</React.Fragment>
      ))}
    </span>
  );
}

function PhoneLine({ lineIdx, parsed, searchQuery, isMatch, isCurrentMatch }: LogLineRowProps) {
  const isError = parsed.kind === 'error';
  return (
    <div id={`log-line-${lineIdx}`} className={cn('label-12-mono flex items-start gap-2 px-4 py-0.5', rowTone(isError, isMatch, isCurrentMatch))}>
      {parsed.time && <span className="flex-none tabular-nums text-gray-900">{parsed.time}</span>}
      <div className={cn('min-w-0 flex-1 whitespace-pre-wrap [overflow-wrap:anywhere]', isError ? 'text-red-900' : 'text-gray-1000')}>
        {parsed.mark === 'check' && <span className="text-green-900">✓ </span>}
        <LineMessage parsed={parsed} searchQuery={searchQuery} />
      </div>
    </div>
  );
}

export function LogLineRow(props: LogLineRowProps) {
  const { lineIdx, parsed, isPhone, searchQuery, isMatch, isCurrentMatch } = props;
  if (isPhone) return <PhoneLine {...props} />;
  const isError = parsed.kind === 'error';
  return (
    <div id={`log-line-${lineIdx}`} className={cn('label-13-mono flex h-[22px] items-center pr-4', rowTone(isError, isMatch, isCurrentMatch))}>
      <span className="w-12 flex-none select-none text-right tabular-nums text-gray-900">{lineIdx + 1}</span>
      <span className="ml-4 w-[8ch] flex-none tabular-nums text-gray-900">{parsed.time}</span>
      <span className={cn('ml-4 flex min-w-0 flex-1 items-center gap-2 whitespace-pre', isError ? 'text-red-900' : 'text-gray-1000')}>
        <span className="flex w-4 flex-none justify-center">
          {parsed.mark === 'group' && <ChevronDown className="h-4 w-4 text-gray-900" strokeWidth={1.5} aria-hidden="true" />}
          {parsed.mark === 'check' && <span className="text-green-900">✓</span>}
        </span>
        <LineMessage parsed={parsed} searchQuery={searchQuery} />
      </span>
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
