import type React from 'react';
import {
  CheckCircle2,
  XCircle,
  Clock,
  Loader2,
  Ban,
  WifiOff,
  Activity,
  AlertTriangle,
} from 'lucide-react';
import { Badge, type BadgeProps } from '@/components/ui/badge';
import { cn } from '@/lib/utils';

export interface RunStatusBadgeProps {
  status?: string | null;
  className?: string;
}

interface StatusMeta {
  label: string;
  variant: NonNullable<BadgeProps['variant']>;
  icon: React.ComponentType<{ className?: string }>;
  spin?: boolean;
}

function getStatusMeta(rawStatus?: string | null): StatusMeta {
  const normalized = (rawStatus || 'unknown').trim().toLowerCase();

  switch (normalized) {
    case 'online':
      return { label: 'Online', variant: 'ok', icon: CheckCircle2 };
    case 'busy':
      return { label: 'Busy', variant: 'info', icon: Activity };
    case 'offline':
      return { label: 'Offline', variant: 'err', icon: WifiOff };
    case 'queued':
    case 'pending':
      return { label: 'Queued', variant: 'warn', icon: Clock };
    case 'in_progress':
    case 'running':
      return { label: 'Running', variant: 'info', icon: Loader2, spin: true };
    case 'completed':
    case 'success':
    case 'succeeded':
      return { label: 'Succeeded', variant: 'ok', icon: CheckCircle2 };
    case 'failed':
    case 'failure':
    case 'error':
      return { label: 'Failed', variant: 'err', icon: XCircle };
    case 'cancelled':
    case 'canceled':
      return { label: 'Cancelled', variant: 'neutral', icon: Ban };
    case 'stale':
      return { label: 'Stale', variant: 'warn', icon: AlertTriangle };
    default:
      return {
        label: rawStatus ? rawStatus : 'Unknown',
        variant: 'neutral',
        icon: Clock,
      };
  }
}

export function RunStatusBadge({ status, className }: RunStatusBadgeProps) {
  const meta = getStatusMeta(status);
  const Icon = meta.icon;

  return (
    <Badge variant={meta.variant} className={cn('font-sans', className)}>
      <Icon className={cn('w-3 h-3 flex-shrink-0', meta.spin && 'animate-spin')} />
      <span>{meta.label}</span>
    </Badge>
  );
}
