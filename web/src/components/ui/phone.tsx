import type * as React from 'react';
import { AnimateIcon } from '@animate-ui/react/icons';
import { ChevronRight } from '@/components/animate-ui/icons/chevron-right';
import { Plus } from '@/components/animate-ui/icons/plus';
import { X } from '@/components/animate-ui/icons/x';
import type { ButtonIcon } from './button';
import { cn } from '@/lib/utils';

export interface ListRowProps {
  icon?: React.ReactNode;
  name: React.ReactNode;
  sub?: React.ReactNode;
  right?: React.ReactNode;
  rightSub?: React.ReactNode;
  /** A control at the right end, beside the row's own button. */
  end?: React.ReactNode;
  mono?: boolean;
  chevron?: boolean;
  onClick?: () => void;
  className?: string;
}

function ListRowContent({ icon, name, sub, right, rightSub, mono, chevron }: ListRowProps) {
  return (
    <>
      {icon && (
        <span className={cn('flex h-5 w-4 shrink-0 items-center text-gray-900', sub && 'mt-[9px] self-start')}>{icon}</span>
      )}
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className={cn('truncate font-medium text-gray-1000', mono ? 'label-13-mono' : 'label-14')}>{name}</span>
        {sub && <span className="label-13 truncate text-gray-900">{sub}</span>}
      </span>
      {right && (
        <span className="label-13 flex shrink-0 flex-col items-end gap-0.5 tabular-nums">
          <span className="text-gray-1000">{right}</span>
          {rightSub && <span className="text-gray-900">{rightSub}</span>}
        </span>
      )}
      {chevron && <ChevronRight size={16} strokeWidth={1.5} className="mr-[-5px] shrink-0 text-gray-900" aria-hidden="true" />}
    </>
  );
}

/** Row with two ends, 56 high with a second line, 44 without. */
export function ListRow(props: ListRowProps) {
  const { sub, end, onClick, className } = props;
  const Tag = onClick ? 'button' : 'div';
  return (
    <div className={cn('flex items-center border-t first:border-t-0', sub ? 'h-14' : 'h-11', end && 'pr-1', className)}>
      <Tag
        type={onClick ? 'button' : undefined}
        onClick={onClick}
        className={cn(
          'flex h-full min-w-0 flex-1 items-center gap-3 pl-4 text-left',
          end ? 'pr-2' : 'pr-4',
          onClick && 'cursor-pointer hover:bg-gray-100 focus-visible:-outline-offset-2'
        )}
      >
        <ListRowContent {...props} />
      </Tag>
      {end}
    </div>
  );
}

/** A filter in use; a tap removes it. */
export function Chip({ children, onRemove }: { children: string; onRemove: () => void }) {
  return (
    <button
      type="button"
      onClick={onRemove}
      aria-label={`Remove filter ${children}`}
      className="label-13 hit-44 inline-flex h-8 shrink-0 cursor-pointer items-center gap-1.5 rounded-2xl bg-gray-200 pl-3 pr-2.5 font-medium text-gray-1000"
    >
      <span>{children}</span>
      <X size={16} strokeWidth={1.5} aria-hidden="true" />
    </button>
  );
}

export interface OptionGroupProps<T extends string> {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  onValueChange: (next: T) => void;
}

export function OptionGroup<T extends string>({ label, value, options, onValueChange }: OptionGroupProps<T>) {
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-2">
      <span className="label-13 text-gray-900" aria-hidden="true">{label}</span>
      <div className="flex flex-wrap gap-2">
        {options.map((option) => (
          <button
            key={option.value}
            type="button"
            aria-pressed={option.value === value}
            onClick={() => onValueChange(option.value)}
            className={cn(
              'label-14 hit-44 h-10 cursor-pointer rounded-lg border px-[13px] text-gray-1000',
              option.value === value ? 'border-gray-1000 bg-gray-200 font-medium' : 'border-gray-400 bg-background-100'
            )}
          >
            {option.label}
          </button>
        ))}
      </div>
    </div>
  );
}

const ABOVE_BOTTOM_BAR = 'fixed right-4 z-40 bottom-[calc(var(--bottom-bar,0px)+16px)]';

/** The one main action of a page. A list under it needs 88 px of free space. */
export function FloatingButton({ label, onClick, disabled, icon: Icon = Plus }: { label: string; onClick: () => void; disabled?: boolean; icon?: ButtonIcon }) {
  return (
    <AnimateIcon animateOnHover asChild>
      <button
        type="button"
        disabled={disabled}
        onClick={onClick}
        aria-label={label}
        data-floating-button
        className={cn(ABOVE_BOTTOM_BAR, 'flex h-14 w-14 cursor-pointer items-center justify-center rounded-full bg-gray-1000 text-background-100 disabled:pointer-events-none disabled:opacity-50')}
      >
        <Icon size={24} strokeWidth={1.5} aria-hidden="true" />
      </button>
    </AnimateIcon>
  );
}

/** One pill of log tools; put tertiary phone IconButtons in it. The log under it needs 80 px of free space. */
export function FloatingTools({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <div className={cn(ABOVE_BOTTOM_BAR, 'flex h-12 items-center rounded-3xl border border-gray-500 bg-background-100 px-[3px]', className)}>
      {children}
    </div>
  );
}
