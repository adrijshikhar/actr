import * as React from 'react';
import { Toast as ToastPrimitives } from 'radix-ui';
import { AnimateIcon } from '@animate-ui/react/icons';
import { AnimatePresence, MotionConfig, motion } from 'motion/react';
import {
  CircleCheck,
  CircleX,
  Info,
  TriangleAlert,
} from 'lucide-react';
import { ArrowRight } from '@/components/animate-ui/icons/arrow-right';
import { LoaderCircle } from '@/components/animate-ui/icons/loader-circle';
import { X } from '@/components/animate-ui/icons/x';
import { getToastAutoDismissMs, type ToastAction, type ToastItem, type ToastKind } from '@/lib/toast-queue';
import { Button } from './button';
import { cn } from '@/lib/utils';

const ToastProvider = ToastPrimitives.Provider;

const ToastViewport = React.forwardRef<
  React.ComponentRef<typeof ToastPrimitives.Viewport>,
  React.ComponentPropsWithoutRef<typeof ToastPrimitives.Viewport>
>(({ className, ...props }, ref) => (
  <ToastPrimitives.Viewport
    ref={ref}
    data-toast-viewport
    className={cn(
      'fixed z-60 flex flex-col gap-3 outline-hidden',
      'bottom-[calc(var(--bottom-bar,0px)+16px)] left-4 right-4 md:bottom-12 md:left-auto md:right-4 md:w-[420px]',
      className
    )}
    {...props}
  />
));
ToastViewport.displayName = ToastPrimitives.Viewport.displayName;

const KIND_ICON: Record<ToastKind, { icon: React.ElementType; className: string }> = {
  success: { icon: CircleCheck, className: 'text-green-900' },
  info: { icon: Info, className: 'text-blue-900' },
  error: { icon: CircleX, className: 'text-red-900' },
  warning: { icon: TriangleAlert, className: 'text-amber-900' },
  progress: { icon: LoaderCircle, className: 'text-gray-900' },
};

function ToastKindIcon({ kind }: { kind: ToastKind }) {
  const { icon: Icon, className } = KIND_ICON[kind];
  const spin = kind === 'progress' ? { animate: true, loop: true } : {};
  return <Icon {...spin} className={cn('mt-0.5 h-4 w-4 shrink-0', className)} aria-hidden="true" />;
}

function usePauseableDismiss(id: string, kind: ToastKind, paused: boolean, onDismiss: (id: string) => void) {
  const autoDismissMs = getToastAutoDismissMs(kind);
  const remainingRef = React.useRef<number | null>(autoDismissMs);
  const startedAtRef = React.useRef<number | null>(null);
  const onDismissRef = React.useRef(onDismiss);
  onDismissRef.current = onDismiss;

  React.useEffect(() => {
    remainingRef.current = autoDismissMs;
    startedAtRef.current = null;
  }, [id, autoDismissMs]);

  React.useEffect(() => {
    if (remainingRef.current === null) return;
    let timer: ReturnType<typeof setTimeout> | null = null;
    const clear = () => { if (timer) { clearTimeout(timer); timer = null; } };
    const pauseClock = () => {
      clear();
      if (startedAtRef.current !== null && remainingRef.current !== null) {
        remainingRef.current = Math.max(0, remainingRef.current - (Date.now() - startedAtRef.current));
        startedAtRef.current = null;
      }
    };
    const schedule = () => {
      clear();
      if (paused || (typeof document !== 'undefined' && document.hidden) || remainingRef.current === null) return;
      startedAtRef.current = Date.now();
      timer = setTimeout(() => onDismissRef.current(id), remainingRef.current);
    };
    const onVisibility = () => (document.hidden ? pauseClock() : schedule());
    schedule();
    document.addEventListener('visibilitychange', onVisibility);
    return () => { pauseClock(); document.removeEventListener('visibilitychange', onVisibility); };
  }, [id, paused]);
}

function ToastActions({ item, onDismiss }: { item: ToastItem; onDismiss: (id: string) => void }) {
  const run = (action: ToastAction) => {
    action.onClick();
    onDismiss(item.id);
  };
  const link = item.action;
  if (!link && !item.actions?.length) return null;
  return (
    <div className="mt-2 flex flex-wrap items-center gap-2">
      {link && (
        <AnimateIcon animateOnHover asChild>
        <button
          type="button"
          onClick={() => run(link)}
          className="label-14 hit-44 inline-flex cursor-pointer items-center gap-1 rounded-sm font-medium text-blue-900 hover:underline"
        >
          <span>{link.label}</span>
          {link.arrow && <ArrowRight size={16} strokeWidth={1.5} aria-hidden="true" />}
        </button>
        </AnimateIcon>
      )}
      {item.actions?.slice(0, 2).map((action) => (
        <Button key={action.label} variant="secondary" size="small" onClick={() => run(action)}>
          {action.label}
        </Button>
      ))}
    </div>
  );
}

function ToastBody({ item, onDismiss }: { item: ToastItem; onDismiss: (id: string) => void }) {
  return (
    <div className="min-w-0 flex-1">
      <ToastPrimitives.Title className="copy-14 font-medium text-gray-1000">{item.title}</ToastPrimitives.Title>
      {item.description && (
        <ToastPrimitives.Description className="copy-14 mt-0.5 text-gray-900">
          {item.description}
        </ToastPrimitives.Description>
      )}
      <ToastActions item={item} onDismiss={onDismiss} />
    </div>
  );
}

export interface ToastCardProps {
  item: ToastItem;
  onDismiss: (id: string) => void;
  cardRef?: React.Ref<HTMLLIElement>;
}

export function ToastCard({ item, onDismiss, cardRef }: ToastCardProps) {
  const [hovered, setHovered] = React.useState(false);
  const [focused, setFocused] = React.useState(false);
  usePauseableDismiss(item.id, item.kind, hovered || focused, onDismiss);

  return (
    <ToastPrimitives.Root
      asChild
      ref={cardRef}
      tabIndex={-1}
      data-toast-id={item.id}
      open
      duration={Infinity}
      onOpenChange={(open) => { if (!open) onDismiss(item.id); }}
      role={item.kind === 'error' ? 'alert' : 'status'}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      onFocus={() => setFocused(true)}
      onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setFocused(false); }}
      className="group pointer-events-auto relative flex w-full items-start gap-3 rounded-xl border border-gray-500 bg-background-100 p-[15px]"
    >
      <motion.li layout initial={getToastOffset()} animate={{ opacity: 1, x: 0, y: 0 }} exit={{ opacity: 0 }}>
      <ToastKindIcon kind={item.kind} />
      <ToastBody item={item} onDismiss={onDismiss} />
      {item.kind !== 'progress' && (
        <AnimateIcon animateOnHover asChild>
        <ToastPrimitives.Close
          aria-label="Dismiss notification"
          className="hit-44 -my-0.5 inline-flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-sm text-gray-900 hover:bg-gray-100 hover:text-gray-1000"
        >
          <X size={16} strokeWidth={1.5} aria-hidden="true" />
        </ToastPrimitives.Close>
        </AnimateIcon>
      )}
      </motion.li>
    </ToastPrimitives.Root>
  );
}

// From the right; on the phone from below.
function getToastOffset() {
  const phone = typeof window.matchMedia === 'function' && window.matchMedia('(max-width: 767px)').matches;
  return phone ? { opacity: 0, x: 0, y: 24 } : { opacity: 0, x: 48, y: 0 };
}

function getNewestToastId(items: ToastItem[]): string | null {
  if (items.length === 0) return null;
  return items.reduce((best, cur) => (cur.createdAt >= best.createdAt ? cur : best), items[0]).id;
}

export interface ToastStackProps {
  items: ToastItem[];
  onDismiss: (id: string) => void;
}

export function ToastStack({ items, onDismiss }: ToastStackProps) {
  const newestRef = React.useRef<HTMLLIElement | null>(null);
  const returnFocusRef = React.useRef<HTMLElement | null>(null);
  const newestId = getNewestToastId(items);

  React.useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'F8' || items.length === 0 || !newestRef.current) return;
      e.preventDefault();
      returnFocusRef.current = document.activeElement as HTMLElement | null;
      const focusable = newestRef.current.querySelector<HTMLElement>('button, [tabindex="0"]');
      (focusable ?? newestRef.current).focus();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [items.length]);

  const handleDismiss = React.useCallback(
    (id: string) => {
      const active = document.activeElement as HTMLElement | null;
      const toastEl = active?.closest('[data-toast-id]') as HTMLElement | null;
      const wasFocused = toastEl?.dataset.toastId === id;
      onDismiss(id);
      if (wasFocused && returnFocusRef.current) {
        returnFocusRef.current.focus();
        returnFocusRef.current = null;
      }
    },
    [onDismiss]
  );

  return (
    <>
      <MotionConfig reducedMotion="user">
        <AnimatePresence>
          {items.map((item) => (
            <ToastCard
              key={item.id}
              item={item}
              onDismiss={handleDismiss}
              cardRef={item.id === newestId ? newestRef : undefined}
            />
          ))}
        </AnimatePresence>
      </MotionConfig>
      <ToastViewport />
    </>
  );
}

export { ToastProvider, ToastViewport };
