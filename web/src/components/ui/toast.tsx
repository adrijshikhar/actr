import * as React from 'react';
import * as ToastPrimitives from '@radix-ui/react-toast';
import {
  ArrowRight,
  CircleCheck,
  CircleX,
  Info,
  LoaderCircle,
  TriangleAlert,
  X,
} from 'lucide-react';
import { getToastAutoDismissMs, type ToastItem, type ToastKind } from '@/lib/toast-queue';
import { cn } from '@/lib/utils';

const ToastProvider = ToastPrimitives.Provider;

const ToastViewport = React.forwardRef<
  React.ComponentRef<typeof ToastPrimitives.Viewport>,
  React.ComponentPropsWithoutRef<typeof ToastPrimitives.Viewport>
>(({ className, ...props }, ref) => (
  <ToastPrimitives.Viewport
    ref={ref}
    className={cn(
      'fixed z-[60] flex flex-col gap-2 outline-none',
      'left-4 right-4 bottom-[52px] md:left-auto md:right-6 md:w-[360px]',
      className
    )}
    {...props}
  />
));
ToastViewport.displayName = ToastPrimitives.Viewport.displayName;

function ToastKindIcon({ kind }: { kind: ToastKind }) {
  switch (kind) {
    case 'success':
      return <CircleCheck className="h-4 w-4 text-actr-ok flex-shrink-0" aria-hidden="true" />;
    case 'info':
      return <Info className="h-4 w-4 text-actr-accent-text flex-shrink-0" aria-hidden="true" />;
    case 'error':
      return <CircleX className="h-4 w-4 text-actr-err flex-shrink-0" aria-hidden="true" />;
    case 'warning':
      return <TriangleAlert className="h-4 w-4 text-actr-warn flex-shrink-0" aria-hidden="true" />;
    case 'progress':
      return <LoaderCircle className="h-4 w-4 text-actr-muted-text animate-spin flex-shrink-0" aria-hidden="true" />;
  }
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

function ToastBody({ item, onDismiss }: { item: ToastItem; onDismiss: (id: string) => void }) {
  return (
    <div className="min-w-0 flex-1">
      <ToastPrimitives.Title className="text-[13px] leading-[20px] font-medium text-actr-heading">
        {item.title}
      </ToastPrimitives.Title>
      {item.description && (
        <ToastPrimitives.Description className="mt-0.5 text-[12px] leading-[16px] text-actr-muted-text">
          {item.description}
        </ToastPrimitives.Description>
      )}
      {item.action && (
        <button
          type="button"
          onClick={() => { item.action?.onClick(); onDismiss(item.id); }}
          className="mt-1.5 inline-flex min-h-[44px] md:min-h-0 items-center gap-1 text-[13px] leading-[20px] font-medium text-actr-accent-text hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface rounded-actr-sm cursor-pointer"
        >
          <span>{item.action.label}</span>
          {item.action.arrow && <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />}
        </button>
      )}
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
      className={cn(
        'group pointer-events-auto relative flex w-full items-start gap-3 rounded-actr border border-actr-border-strong bg-actr-surface py-3 pr-3 pl-4 focus:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent',
        'data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=closed]:animate-out data-[state=closed]:fade-out-0'
      )}
    >
      <div className="mt-0.5"><ToastKindIcon kind={item.kind} /></div>
      <ToastBody item={item} onDismiss={onDismiss} />
      {item.kind !== 'progress' && (
        <ToastPrimitives.Close
          aria-label="Dismiss notification"
          className="inline-flex h-11 w-11 md:h-6 md:w-6 -m-2 md:m-0 items-center justify-center rounded-actr-sm text-actr-muted-text hover:bg-actr-muted hover:text-actr-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface cursor-pointer flex-shrink-0"
        >
          <X className="h-3.5 w-3.5" aria-hidden="true" />
        </ToastPrimitives.Close>
      )}
    </ToastPrimitives.Root>
  );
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
      {items.map((item) => (
        <ToastCard
          key={item.id}
          item={item}
          onDismiss={handleDismiss}
          cardRef={item.id === newestId ? newestRef : undefined}
        />
      ))}
      <ToastViewport />
    </>
  );
}

export { ToastProvider, ToastViewport };
