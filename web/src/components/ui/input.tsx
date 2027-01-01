import * as React from 'react';
import { cn } from '@/lib/utils';

export interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {
  error?: string;
  sizeVariant?: 'default' | 'phone';
  leadingIcon?: React.ReactNode;
  trailingElement?: React.ReactNode;
}

function getInputClassName(
  hasError: boolean,
  sizeVariant: 'default' | 'phone',
  hasLead: boolean,
  hasTrail: boolean,
  className?: string
) {
  return cn(
    'w-full rounded-actr border bg-actr-secondary text-[13px] text-actr-fg placeholder:text-actr-muted-text transition-colors duration-150',
    'focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50',
    sizeVariant === 'phone' ? 'h-11' : 'h-8',
    hasLead ? 'pl-8' : 'pl-2.5',
    hasTrail ? 'pr-9' : 'pr-2.5',
    hasError
      ? 'border-actr-err-solid ring-1 ring-inset ring-actr-err-solid'
      : 'border-actr-input hover:border-actr-muted-text focus-visible:border-actr-accent focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-actr-accent',
    className
  );
}

const Input = React.forwardRef<HTMLInputElement, InputProps>(
  ({ className, error, sizeVariant = 'default', leadingIcon, trailingElement, disabled, id, ...props }, ref) => {
    const fallbackId = React.useId();
    const fieldId = id ?? fallbackId;
    const errorId = error ? `${fieldId}-error` : undefined;

    return (
      <div className="w-full">
        <div className="relative flex items-center">
          {leadingIcon && (
            <span className="pointer-events-none absolute left-2.5 flex items-center text-actr-muted-text">
              {leadingIcon}
            </span>
          )}
          <input
            ref={ref}
            id={fieldId}
            disabled={disabled}
            aria-invalid={Boolean(error) || undefined}
            aria-describedby={errorId}
            className={getInputClassName(Boolean(error), sizeVariant, Boolean(leadingIcon), Boolean(trailingElement), className)}
            {...props}
          />
          {trailingElement && <div className="absolute right-1.5 flex items-center">{trailingElement}</div>}
        </div>
        {error && <p id={errorId} className="mt-1 text-[12px] leading-[16px] text-actr-err">{error}</p>}
      </div>
    );
  }
);
Input.displayName = 'Input';

export { Input };
