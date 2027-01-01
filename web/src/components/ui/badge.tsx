import * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/utils';

const badgeVariants = cva(
  'inline-flex items-center gap-1.5 rounded-[4px] border px-2 py-0.5 text-[12px] leading-4 font-medium transition-colors focus-visible:outline-2 focus-visible:outline-ring focus-visible:outline-offset-2 whitespace-nowrap',
  {
    variants: {
      variant: {
        ok: 'border-status-ok/40 bg-status-ok-bg text-status-ok',
        warn: 'border-status-warn/40 bg-status-warn-bg text-status-warn',
        err: 'border-status-err/40 bg-status-err-bg text-status-err',
        info: 'border-accent-foreground/40 bg-selection text-accent-foreground',
        neutral: 'border-border-strong bg-surface-2 text-foreground-secondary',
        /* Transitional aliases */
        success: 'border-status-ok/40 bg-status-ok-bg text-status-ok',
        warning: 'border-status-warn/40 bg-status-warn-bg text-status-warn',
        destructive: 'border-status-err/40 bg-status-err-bg text-status-err',
        secondary: 'border-border-strong bg-surface-2 text-foreground-secondary',
        default: 'border-transparent bg-accent-fill text-accent-on-fill',
        outline: 'border-border-strong text-foreground',
      },
    },
    defaultVariants: {
      variant: 'neutral',
    },
  }
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLDivElement>,
    VariantProps<typeof badgeVariants> {}

function Badge({ className, variant, ...props }: BadgeProps) {
  return <div className={cn(badgeVariants({ variant }), className)} {...props} />;
}

export { Badge, badgeVariants };
