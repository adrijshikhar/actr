import * as React from 'react';
import { cn } from '@/lib/utils';

/** A titled block of rows with a line between them, no box. */
export function Group({ title, children }: { title?: string; children: React.ReactNode }) {
  return (
    <div>
      {title && <h4 className="heading-14 mb-3 text-gray-1000">{title}</h4>}
      <div className="[&>:not(:first-child)]:border-t">{children}</div>
    </div>
  );
}

export interface RowProps {
  name: React.ReactNode;
  caption?: React.ReactNode;
  lead?: React.ReactNode;
  /** One control at the right end. */
  children?: React.ReactNode;
  /** Puts the control on its own line (phone, for wide controls). */
  stack?: boolean;
}

/** 48 high, 64 with a caption. */
export function Row({ name, caption, lead, children, stack }: RowProps) {
  return (
    <div className={cn('flex py-1.5', caption ? 'min-h-16' : 'min-h-12', stack ? 'flex-col gap-2 py-3' : 'items-center gap-3')}>
      <div className="flex min-w-0 flex-1 items-center gap-3">
        {lead}
        <div className="min-w-0 flex-1">
          <div className="label-14 font-medium text-gray-1000">{name}</div>
          {caption && <div className="copy-13 text-gray-900">{caption}</div>}
        </div>
      </div>
      {children && <div className={cn('shrink-0', stack && 'w-full')}>{children}</div>}
    </div>
  );
}
