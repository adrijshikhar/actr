import * as React from 'react';
import { Fade } from '@animate-ui/react/primitives/effects/fade';
import { cn } from '@/lib/utils';

export { Highlight, HighlightItem } from '@animate-ui/react/primitives/effects/highlight';

/** Page change and skeleton to content: 150 ms, nothing slides. */
export function FadeIn({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <Fade transition={{ duration: 0.15 }} className={className}>
      {children}
    </Fade>
  );
}

/** A new row fades in and its tint fades out. Pass one element that takes a className. */
export function RowFade({ children }: { children: React.ReactElement<{ className?: string }> }) {
  return (
    <Fade asChild transition={{ duration: 0.2 }}>
      {React.cloneElement(children, { className: cn(children.props.className, 'row-new') })}
    </Fade>
  );
}
