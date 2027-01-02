import type * as React from 'react';
import { CircleCheck, CircleX, Info, TriangleAlert } from 'lucide-react';
import { cn } from '@/lib/utils';

export type NoteTone = 'gray' | 'blue' | 'amber' | 'red' | 'green';

const TONES = {
  gray: { icon: Info, line: 'border-gray-400', text: 'text-gray-900', fill: '' },
  blue: { icon: Info, line: 'border-blue-400', text: 'text-blue-900', fill: 'bg-blue-200' },
  amber: { icon: TriangleAlert, line: 'border-amber-400', text: 'text-amber-900', fill: 'bg-amber-200' },
  red: { icon: CircleX, line: 'border-red-400', text: 'text-red-900', fill: 'bg-red-200' },
  green: { icon: CircleCheck, line: 'border-green-400', text: 'text-green-900', fill: 'bg-green-200' },
} as const;

export interface NoteProps {
  tone: NoteTone;
  /** Tinted: only for what stops the work. */
  filled?: boolean;
  title?: React.ReactNode;
  children?: React.ReactNode;
  action?: React.ReactNode;
  className?: string;
}

export function Note({ tone, filled = false, title, children, action, className }: NoteProps) {
  const { icon: Icon, line, text, fill } = TONES[tone];
  return (
    <div
      role={tone === 'red' ? 'alert' : 'status'}
      className={cn(
        'copy-14 flex flex-wrap gap-3 border',
        action ? 'items-center rounded-[10px] py-1.5 pl-[11px] pr-[7px]' : 'items-start rounded-md px-[11px] py-[7px]',
        line,
        text,
        filled && fill ? fill : 'bg-background-100',
        className
      )}
    >
      <Icon className={cn('h-4 w-4 flex-shrink-0', title && children ? 'mt-0.5 self-start' : 'my-0.5')} aria-hidden="true" />
      <div className="min-w-0 flex-1 basis-40">
        {title && <div className="font-medium">{title}</div>}
        {children && <div>{children}</div>}
      </div>
      {action && <div className="ml-auto flex-shrink-0">{action}</div>}
    </div>
  );
}
