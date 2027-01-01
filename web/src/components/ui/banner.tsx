import * as React from 'react';
import { CircleAlert, Info, TriangleAlert } from 'lucide-react';
import { Button } from './button';
import { cn } from '@/lib/utils';

export type BannerKind = 'error' | 'warning' | 'info';

const BANNER_STYLES: Record<BannerKind, string> = {
  error: 'border-actr-err-line bg-actr-err-bg text-actr-err',
  warning: 'border-actr-warn-line bg-actr-warn-bg text-actr-warn',
  info: 'border-actr-accent-line bg-actr-selection text-actr-accent-text',
};

const BANNER_ICON: Record<BannerKind, React.ReactNode> = {
  error: <CircleAlert className="h-4 w-4 flex-shrink-0" aria-hidden="true" />,
  warning: <TriangleAlert className="h-4 w-4 flex-shrink-0" aria-hidden="true" />,
  info: <Info className="h-4 w-4 flex-shrink-0" aria-hidden="true" />,
};

export interface BannerProps {
  kind: BannerKind;
  title?: React.ReactNode;
  children?: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}

export function Banner({ kind, title, children, action, className }: BannerProps) {
  const isMultiLine = Boolean(title && children);
  return (
    <div
      role={kind === 'error' ? 'alert' : 'status'}
      className={cn(
        'flex flex-col sm:flex-row sm:items-center justify-between gap-3 rounded-actr border px-4 min-h-[42px]',
        isMultiLine ? 'py-3' : 'py-[10px]',
        BANNER_STYLES[kind],
        className
      )}
    >
      <div className={cn('flex gap-2.5 min-w-0', isMultiLine ? 'items-start' : 'items-center')}>
        <span className={cn('flex-shrink-0', isMultiLine && 'mt-0.5')}>{BANNER_ICON[kind]}</span>
        <div className="min-w-0 space-y-0.5">
          {title && <div className="text-[15px] leading-[22px] font-semibold">{title}</div>}
          {children && <div className="text-[13px] leading-[20px]">{children}</div>}
        </div>
      </div>
      {action && <div className="flex-shrink-0">{action}</div>}
    </div>
  );
}

function InlineCode({ children }: { children: React.ReactNode }) {
  return (
    <code className="rounded-actr-sm bg-actr-secondary px-1.5 py-0.5 font-mono text-[12px] text-actr-heading border border-actr-border">
      {children}
    </code>
  );
}

export interface DaemonStoppedBannerProps {
  onStartDaemon?: () => void;
  starting?: boolean;
  className?: string;
}

export function DaemonStoppedBanner({
  onStartDaemon,
  starting = false,
  className,
}: DaemonStoppedBannerProps) {
  return (
    <Banner
      kind="error"
      title="Daemon is stopped"
      className={className}
      action={
        onStartDaemon && (
          <Button
            variant="primary"
            onClick={onStartDaemon}
            pending={starting}
            pendingLabel="Starting…"
          >
            Start daemon
          </Button>
        )
      }
    >
      Jobs will not run. Start it here, or run <InlineCode>actr service start</InlineCode>
    </Banner>
  );
}

export interface AccessTokenBannerProps {
  origin?: string;
  className?: string;
}

export function AccessTokenBanner({ origin, className }: AccessTokenBannerProps) {
  const browserOrigin =
    origin ?? (typeof window !== 'undefined' ? window.location.origin : '');
  const tokenUrl = browserOrigin ? `${browserOrigin}/?token=YOUR_TOKEN` : '/?token=YOUR_TOKEN';

  return (
    <Banner kind="error" title="Access token needed" className={className}>
      <div className="space-y-1">
        <p>
          Open the dashboard once as <InlineCode>{tokenUrl}</InlineCode>
        </p>
        <p>
          No token? On that computer, run <InlineCode>actr web stop</InlineCode> and then{' '}
          <InlineCode>actr web start</InlineCode>
        </p>
      </div>
    </Banner>
  );
}
