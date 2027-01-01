import * as React from 'react';
import { Check, Command, Copy } from 'lucide-react';
import { cn } from '@/lib/utils';

export interface SwitchProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
  id?: string;
  'aria-label'?: string;
  'aria-labelledby'?: string;
}

export function Switch({
  checked,
  onCheckedChange,
  disabled = false,
  id,
  'aria-label': ariaLabel,
  'aria-labelledby': ariaLabelledBy,
}: SwitchProps) {
  return (
    <button
      id={id}
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel}
      aria-labelledby={ariaLabelledBy}
      disabled={disabled}
      onClick={() => onCheckedChange(!checked)}
      className={cn(
        'relative inline-flex h-5 w-9 flex-shrink-0 items-center rounded-full p-0.5 transition-colors duration-150 cursor-pointer after:absolute after:-inset-y-3 after:-inset-x-1 md:after:inset-0',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface',
        'disabled:cursor-not-allowed disabled:opacity-50',
        checked ? 'bg-actr-accent' : 'bg-actr-input'
      )}
    >
      <span
        className={cn(
          'pointer-events-none inline-block h-4 w-4 rounded-full bg-actr-switch-knob transition-transform duration-150',
          checked ? 'translate-x-4' : 'translate-x-0'
        )}
      />
    </button>
  );
}

export interface SegmentedOption<T extends string> {
  value: T;
  label: string;
  icon?: React.ReactNode;
}

export interface SegmentedControlProps<T extends string> {
  value: T;
  options: SegmentedOption<T>[];
  onValueChange: (next: T) => void;
  'aria-label'?: string;
  className?: string;
}

function getNextSegmentIndex(key: string, idx: number, count: number): number | null {
  if (key === 'ArrowRight' || key === 'ArrowDown') return (idx + 1) % count;
  if (key === 'ArrowLeft' || key === 'ArrowUp') return (idx - 1 + count) % count;
  if (key === 'Home') return 0;
  if (key === 'End') return count - 1;
  return null;
}

function SegmentButton<T extends string>({
  option,
  active,
  buttonRef,
  onKeyDown,
  onClick,
}: {
  option: SegmentedOption<T>;
  active: boolean;
  buttonRef: (el: HTMLButtonElement | null) => void;
  onKeyDown: (e: React.KeyboardEvent<HTMLButtonElement>) => void;
  onClick: () => void;
}) {
  return (
    <button
      ref={buttonRef}
      type="button"
      role="radio"
      aria-checked={active}
      tabIndex={active ? 0 : -1}
      onKeyDown={onKeyDown}
      onClick={onClick}
      className={cn(
        'inline-flex h-11 md:h-[26px] items-center gap-1.5 rounded-actr-sm border px-2.5 text-[12px] leading-[16px] font-medium transition-colors duration-150 cursor-pointer',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-secondary',
        active
          ? 'border-actr-border-strong bg-actr-surface text-actr-fg'
          : 'border-transparent text-actr-muted-text hover:bg-actr-muted hover:text-actr-fg'
      )}
    >
      {option.icon}
      <span>{option.label}</span>
    </button>
  );
}

export function SegmentedControl<T extends string>({
  value,
  options,
  onValueChange,
  'aria-label': ariaLabel,
  className,
}: SegmentedControlProps<T>) {
  const btnRefs = React.useRef<Array<HTMLButtonElement | null>>([]);
  const handleKeyDown = (e: React.KeyboardEvent<HTMLButtonElement>, idx: number) => {
    const nextIdx = getNextSegmentIndex(e.key, idx, options.length);
    if (nextIdx === null || !options[nextIdx]) return;
    e.preventDefault();
    onValueChange(options[nextIdx].value);
    btnRefs.current[nextIdx]?.focus();
  };

  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      className={cn('inline-flex h-auto md:h-8 items-center rounded-actr border border-actr-border bg-actr-secondary p-[3px] select-none', className)}
    >
      {options.map((option, idx) => (
        <SegmentButton
          key={option.value}
          option={option}
          active={option.value === value}
          buttonRef={(el) => { btnRefs.current[idx] = el; }}
          onKeyDown={(e) => handleKeyDown(e, idx)}
          onClick={() => onValueChange(option.value)}
        />
      ))}
    </div>
  );
}

export interface CheckboxProps {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
  id?: string;
  'aria-label'?: string;
}

export function Checkbox({
  checked,
  onCheckedChange,
  disabled = false,
  id,
  'aria-label': ariaLabel,
}: CheckboxProps) {
  return (
    <button
      id={id}
      type="button"
      role="checkbox"
      aria-checked={checked}
      aria-label={ariaLabel}
      disabled={disabled}
      onClick={() => onCheckedChange(!checked)}
      className={cn(
        'inline-flex h-4 w-4 flex-shrink-0 items-center justify-center rounded-actr-sm border transition-colors duration-150 cursor-pointer',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface',
        'disabled:cursor-not-allowed disabled:opacity-50',
        checked
          ? 'border-actr-accent bg-actr-accent text-actr-switch-knob'
          : 'border-actr-input bg-actr-secondary hover:border-actr-muted-text'
      )}
    >
      {checked && <Check className="h-3 w-3 stroke-[2.5]" aria-hidden="true" />}
    </button>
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
        'inline-flex h-6 items-center justify-center rounded-actr-sm border border-actr-border-strong bg-actr-secondary font-mono text-[12px] leading-[16px] text-actr-fg select-none',
        kind === 'command' ? 'w-6 px-0' : 'min-w-[24px] px-1.5',
        className
      )}
    >
      {kind === 'command' ? <Command className="h-3 w-3" aria-label="Command" /> : children}
    </kbd>
  );
}

export interface CommandCopyProps {
  command: string;
  className?: string;
}

export function CommandCopy({ command, className }: CommandCopyProps) {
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
      // Clipboard unavailable
    }
  };

  return (
    <button
      type="button"
      onClick={handleCopy}
      aria-label={`Copy command ${command}`}
      className={cn(
        'inline-flex h-11 md:h-8 items-center gap-2 rounded-actr border border-actr-border bg-actr-secondary px-2.5 font-mono text-[12px] leading-[16px] text-actr-fg transition-colors cursor-pointer',
        'hover:bg-actr-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-surface',
        className
      )}
    >
      <span className="truncate">{command}</span>
      {copied ? (
        <Check className="h-3.5 w-3.5 text-actr-ok flex-shrink-0" aria-hidden="true" />
      ) : (
        <Copy className="h-3.5 w-3.5 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
      )}
    </button>
  );
}
