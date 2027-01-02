import type * as React from 'react';
import { cn } from '@/lib/utils';

/** A name that a person gave, inside a title. `sheet` is for the title of a phone sheet. */
export function NameInTitle({ children, sheet = false }: { children: React.ReactNode; sheet?: boolean }) {
  return (
    // Inline, not a box: screen readers would put spaces around a box.
    <code
      className={cn(
        'box-decoration-clone rounded-md bg-gray-200 px-2 font-mono font-medium text-gray-1000 wrap-anywhere',
        // 3 px and the space beside it make 8 to a word; before a question mark 3 px stand alone.
        sheet ? 'py-[3px] text-[14px] leading-6' : 'mx-[3px] py-0.5 text-[18px] leading-7'
      )}
    >
      {children}
    </code>
  );
}
