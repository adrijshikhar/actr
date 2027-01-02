import { Check, Copy, Maximize2, Minimize2, Search } from 'lucide-react';
import { IconButton, ReloadButton } from '@/components/ui/button';
import { FloatingTools } from '@/components/ui/phone';
import type { LogTimeMode } from '@/lib/format';
import { cn } from '@/lib/utils';
import { LiveMark } from './PhoneRunHead';

export interface LogToolsProps {
  isSearchOpen: boolean;
  copied: boolean;
  canCopy: boolean;
  onToggleSearch: () => void;
  onCopy: () => void;
}

function SearchAndCopy({ isSearchOpen, copied, canCopy, onToggleSearch, onCopy, isPhone, children }: LogToolsProps & {
  isPhone: boolean;
  children?: React.ReactNode;
}) {
  const button = { variant: isPhone ? 'tertiary' : 'secondary', size: isPhone ? 'phone' : 'tiny' } as const;
  return (
    <>
      <IconButton {...button} label="Search logs" icon={Search} aria-pressed={isSearchOpen}
        onClick={onToggleSearch} className={cn(isSearchOpen && 'bg-gray-200')} />
      {children}
      <IconButton {...button} label={copied ? 'Copied' : 'Copy logs'} icon={copied ? Check : Copy} onClick={onCopy} disabled={!canCopy} />
    </>
  );
}

export interface LogToolbarProps extends LogToolsProps {
  lineCount: number;
  title?: string;
  logTimes: LogTimeMode;
  isStreaming: boolean;
  isFullscreen: boolean;
  onReload?: () => void | Promise<void>;
  onToggleFullscreen: () => void;
}

/** Desktop head of the log card. */
export function LogToolbar({ lineCount, title, logTimes, isStreaming, isFullscreen, onReload, onToggleFullscreen, ...tools }: LogToolbarProps) {
  return (
    <div className="flex h-10 shrink-0 select-none items-center justify-between gap-4 border-b px-4 pt-px font-sans">
      <div className="flex min-w-0 items-center gap-4">
        {isStreaming && <LiveMark className="label-13" />}
        {title && <span className="label-13 truncate font-medium text-gray-1000" title={title}>{title}</span>}
        <span className="label-13 flex-none tabular-nums text-gray-900">{lineCount.toLocaleString('en-US')} {lineCount === 1 ? 'line' : 'lines'}</span>
        <span className="label-13 flex-none text-gray-900">{logTimes === 'utc' ? 'UTC' : 'Local'}</span>
      </div>
      <div className="flex flex-none items-center gap-2">
        <SearchAndCopy {...tools} isPhone={false}>
          {onReload && <ReloadButton size="tiny" onReload={onReload} />}
        </SearchAndCopy>
        <IconButton size="tiny" label={isFullscreen ? 'Exit full screen' : 'Full screen'} icon={isFullscreen ? Minimize2 : Maximize2} onClick={onToggleFullscreen} />
      </div>
    </div>
  );
}

export function LogPhoneTools(props: LogToolsProps) {
  return (
    <FloatingTools>
      <SearchAndCopy {...props} isPhone />
    </FloatingTools>
  );
}
