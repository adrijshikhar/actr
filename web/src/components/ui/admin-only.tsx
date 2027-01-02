import * as React from 'react';
import { createPortal } from 'react-dom';
import { useOptionalAppContext } from '@/components/settings/useOptionalAppContext';
import type { Role } from '@/lib/servers-api';
import { TooltipContent, TooltipProvider, TooltipRoot, TooltipTrigger } from './tooltip';

const TIP = 'Needs an admin key';

/** The role on the chosen server; admin while unknown, the server checks anyway. */
export function useRole(): Role {
  return useOptionalAppContext()?.servers?.info?.role ?? 'admin';
}

/** The role on this machine. */
export function useLocalRole(): Role {
  return useOptionalAppContext()?.servers?.local?.role ?? 'admin';
}

type Props = Record<string, unknown>;

interface AdminOnlyProps extends Props {
  allowed: boolean;
  side?: 'bottom' | 'right';
  children: React.ReactElement;
}

/**
 * Disabled, not hidden. The child is never wrapped and the tooltip has its own anchor: a Radix
 * trigger around a tab or a checkbox would overwrite its data-state, and the child would remount
 * (and lose the focus) when the role changes.
 */
export function AdminOnly({ allowed, side = 'bottom', children, ...rest }: AdminOnlyProps) {
  const id = React.useId();
  const [anchor, setAnchor] = React.useState<DOMRect | null>(null);
  const touch = React.useRef(false);
  const timer = React.useRef<ReturnType<typeof setTimeout>>(undefined);
  const close = () => { clearTimeout(timer.current); setAnchor(null); };
  const open = (target: Element) => { clearTimeout(timer.current); setAnchor(target.getBoundingClientRect()); };
  React.useEffect(() => () => clearTimeout(timer.current), []);

  const block = (event: React.SyntheticEvent) => { event.preventDefault(); event.stopPropagation(); };
  const gate: Props = allowed ? {} : {
    'aria-disabled': true,
    'aria-describedby': id,
    'data-needs-admin': '',
    disabled: false,
    onClickCapture: (event: React.MouseEvent) => {
      block(event);
      if (!touch.current) return;
      open(event.currentTarget);
      timer.current = setTimeout(close, 4000);
    },
    // Replaced, not captured: on one element React runs onChange also after a stopped capture.
    onChange: block,
    onPointerDownCapture: (event: React.PointerEvent) => {
      touch.current = event.pointerType === 'touch';
      event.stopPropagation();
    },
    // Radix tabs choose on mousedown, and a select opens its list on it.
    onMouseDownCapture: (event: React.MouseEvent<HTMLElement>) => { block(event); event.currentTarget.focus(); },
    onKeyDownCapture: (event: React.KeyboardEvent<HTMLElement>) => {
      touch.current = false;
      // A Radix tab chooses on Enter and Space with Ctrl or Cmd too.
      if (event.key === 'Enter' || event.key === ' ') return block(event);
      if (event.metaKey || event.ctrlKey || event.key === 'Tab' || event.key === 'Escape') return;
      if (event.currentTarget.tagName === 'SELECT') block(event);
    },
    onFocusCapture: (event: React.FocusEvent) => {
      // A Radix tab also chooses on focus.
      if (event.currentTarget.getAttribute('role') === 'tab') event.stopPropagation();
      if (!touch.current) open(event.currentTarget);
    },
    onBlur: close,
    onPointerEnter: (event: React.PointerEvent) => { if (event.pointerType !== 'touch') open(event.currentTarget); },
    onPointerLeave: (event: React.PointerEvent) => { if (event.pointerType !== 'touch') close(); },
  };

  return (
    <>
      {React.cloneElement(children as React.ReactElement<Props>, { ...rest, ...gate })}
      {!allowed && createPortal(<span id={id} hidden>{TIP}</span>, document.body)}
      {!allowed && anchor && (
        <TooltipProvider>
          <TooltipRoot open onOpenChange={(next) => { if (!next) close(); }}>
            {createPortal(
              <TooltipTrigger asChild>
                <span
                  aria-hidden="true"
                  className="pointer-events-none fixed"
                  style={{ top: anchor.top, left: anchor.left, width: anchor.width, height: anchor.height }}
                />
              </TooltipTrigger>,
              document.body
            )}
            {/* It must not take the click of the control that it covers. */}
            <TooltipContent side={side} collisionPadding={8} className="pointer-events-none">{TIP}</TooltipContent>
          </TooltipRoot>
        </TooltipProvider>
      )}
    </>
  );
}
