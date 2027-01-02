import * as React from 'react';
import * as CheckboxPrimitive from '@animate-ui/react/primitives/radix-ui/checkbox';
import * as SwitchPrimitive from '@animate-ui/react/primitives/radix-ui/switch';
import { AnimateIcon } from '@animate-ui/react/icons';
import { Command } from 'lucide-react';
import { Check } from '@/components/animate-ui/icons/check';
import { Copy } from '@/components/animate-ui/icons/copy';
import { Highlight, HighlightItem } from './motion';
import { cn } from '@/lib/utils';

export interface ToggleProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
  id?: string;
  'aria-label'?: string;
  'aria-labelledby'?: string;
}

export function Toggle(props: ToggleProps) {
  return (
    <SwitchPrimitive.Root
      className={cn(
        // The knob is placed by layout: its motion owns the transform.
        'hit-44 inline-flex h-4 w-7 shrink-0 cursor-pointer items-center justify-start rounded-full p-0.5 transition-colors duration-150 data-[state=checked]:justify-end',
        'disabled:cursor-not-allowed disabled:opacity-50',
        props.checked ? 'bg-blue-700' : 'bg-gray-700'
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb className="pointer-events-none block h-3 w-3 rounded-full bg-knob" />
    </SwitchPrimitive.Root>
  );
}

export interface SwitchOption<T extends string> {
  value: T;
  label: string;
  icon?: React.ReactNode;
}

export interface SwitchProps<T extends string> {
  value: T;
  options: SwitchOption<T>[];
  onValueChange: (next: T) => void;
  'aria-label'?: string;
  className?: string;
}

function getNextOptionIndex(key: string, idx: number, count: number): number | null {
  if (key === 'ArrowRight' || key === 'ArrowDown') return (idx + 1) % count;
  if (key === 'ArrowLeft' || key === 'ArrowUp') return (idx - 1 + count) % count;
  if (key === 'Home') return 0;
  if (key === 'End') return count - 1;
  return null;
}

function OneOfFew<T extends string>({ value, options, onValueChange, className, ...props }: SwitchProps<T>) {
  const btnRefs = React.useRef<Array<HTMLButtonElement | null>>([]);
  const handleKeyDown = (e: React.KeyboardEvent<HTMLButtonElement>, idx: number) => {
    const nextIdx = getNextOptionIndex(e.key, idx, options.length);
    if (nextIdx === null || !options[nextIdx]) return;
    e.preventDefault();
    onValueChange(options[nextIdx].value);
    btnRefs.current[nextIdx]?.focus();
  };

  return (
    <div
      role="radiogroup"
      className={cn('inline-flex h-8 select-none rounded-md border bg-background-100 p-[3px]', className)}
      {...props}
    >
      <Highlight controlledItems value={value} className="inset-0 rounded-sm bg-gray-200">
      {options.map((option, idx) => {
        const active = option.value === value;
        return (
          <HighlightItem key={option.value} value={option.value} as="span" className="flex flex-1">
          <button
            ref={(el) => { btnRefs.current[idx] = el; }}
            type="button"
            role="radio"
            aria-checked={active}
            tabIndex={active ? 0 : -1}
            onKeyDown={(e) => handleKeyDown(e, idx)}
            onClick={() => onValueChange(option.value)}
            className={cn(
              'label-13 hit-44 inline-flex w-full cursor-pointer items-center justify-center gap-1.5 rounded-sm px-2.5 font-medium transition-colors duration-150',
              active ? 'text-gray-1000' : 'text-gray-900 hover:bg-gray-100'
            )}
          >
            {option.icon}
            <span>{option.label}</span>
          </button>
          </HighlightItem>
        );
      })}
      </Highlight>
    </div>
  );
}

/** One of a few. With `checked` it is the old name of Toggle. */
export function Switch<T extends string>(props: SwitchProps<T> | ToggleProps) {
  // old names, remove when no view uses them
  if ('checked' in props) return <Toggle {...props} />;
  return <OneOfFew {...props} />;
}

// old names, remove when no view uses them
export const SegmentedControl = OneOfFew;
export type SegmentedOption<T extends string> = SwitchOption<T>;

export interface CheckboxProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
  id?: string;
  'aria-label'?: string;
}

export function Checkbox({ onCheckedChange, ...props }: CheckboxProps) {
  const { checked } = props;
  return (
    <CheckboxPrimitive.Root
      onCheckedChange={(next) => onCheckedChange(next === true)}
      className={cn(
        'hit-44 inline-flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded-sm border transition-colors duration-150',
        'disabled:cursor-not-allowed disabled:opacity-50',
        checked ? 'border-gray-1000 bg-gray-1000 text-background-100' : 'border-gray-700 bg-background-100'
      )}
      {...props}
    >
      <CheckboxPrimitive.Indicator className="inline-flex">
        <Check size={12} strokeWidth={3} aria-hidden="true" />
      </CheckboxPrimitive.Indicator>
    </CheckboxPrimitive.Root>
  );
}

export interface KeycapProps {
  kind?: 'default' | 'command';
  children?: React.ReactNode;
  className?: string;
}

export function Keycap({ kind = 'default', children, className }: KeycapProps) {
  return (
    <kbd
      className={cn(
        'label-12 inline-flex h-6 min-w-[24px] select-none items-center justify-center rounded-sm border bg-background-100 px-1.5 font-sans text-gray-1000',
        className
      )}
    >
      {kind === 'command' ? <Command className="h-3 w-3" aria-label="Command" aria-hidden={false} /> : children}
    </kbd>
  );
}

export interface CommandBoxProps {
  command: string;
  /** 40 high, or 32 when small. */
  size?: 'small' | 'default';
  className?: string;
}

export function CommandBox({ command, size = 'default', className }: CommandBoxProps) {
  const [copied, setCopied] = React.useState(false);
  const timerRef = React.useRef<ReturnType<typeof setTimeout> | null>(null);

  React.useEffect(() => {
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, []);

  const handleCopy = async () => {
    if (typeof navigator === 'undefined' || !navigator.clipboard?.writeText) return;
    try {
      await navigator.clipboard.writeText(command);
      setCopied(true);
      if (timerRef.current) clearTimeout(timerRef.current);
      timerRef.current = setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard unavailable: the icon stays "copy", so nothing claims success.
    }
  };

  return (
    <AnimateIcon animateOnHover asChild>
    <button
      type="button"
      onClick={handleCopy}
      aria-label={`Copy command ${command}`}
      className={cn(
        'label-13-mono hit-44 inline-flex max-w-full cursor-pointer items-center justify-between gap-3 rounded-md border bg-background-100 px-[11px] text-gray-1000 hover:bg-gray-100',
        size === 'small' ? 'h-8' : 'h-10',
        className
      )}
    >
      <span className="truncate">{command}</span>
      {copied ? (
        <Check animate size={16} strokeWidth={1.5} className="shrink-0 text-green-900" aria-hidden="true" />
      ) : (
        <Copy size={16} strokeWidth={1.5} className="shrink-0 text-gray-900" aria-hidden="true" />
      )}
    </button>
    </AnimateIcon>
  );
}

// old names, remove when no view uses them
export function CommandCopy(props: CommandBoxProps) {
  return <CommandBox size="small" {...props} />;
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={cn('animate-pulse rounded-[5px] bg-gray-100', className)} />;
}

const DOT_TONE = {
  green: 'bg-green-700',
  red: 'bg-red-700',
  amber: 'bg-amber-700',
  blue: 'bg-blue-700',
  gray: 'bg-gray-700',
} as const;

export function Dot({ tone = 'green', className }: { tone?: keyof typeof DOT_TONE; className?: string }) {
  return (
    <span aria-hidden="true" className={cn('inline-block h-2 w-2 shrink-0 rounded-full', DOT_TONE[tone], className)} />
  );
}
