import * as React from 'react';
import { ChevronDown } from 'lucide-react';
import { cn } from '@/lib/utils';

export interface SelectProps extends React.SelectHTMLAttributes<HTMLSelectElement> {
  error?: string;
  sizeVariant?: 'default' | 'phone';
  leadingIcon?: React.ReactNode;
}

const Select = React.forwardRef<HTMLSelectElement, SelectProps>(
  ({ className, error, sizeVariant = 'default', leadingIcon, children, id, ...props }, ref) => {
    const fallbackId = React.useId();
    const fieldId = id ?? fallbackId;
    const errorId = error ? `${fieldId}-error` : undefined;
    const heightClass = sizeVariant === 'phone' ? 'h-11' : 'h-8';

    return (
      <div className="w-full">
        <div className="relative flex items-center">
          {leadingIcon && (
            <span className="pointer-events-none absolute left-2.5 flex items-center text-actr-muted-text">
              {leadingIcon}
            </span>
          )}
          <select
            ref={ref}
            id={fieldId}
            aria-invalid={Boolean(error) || undefined}
            aria-describedby={errorId}
            className={cn(
              'w-full appearance-none rounded-actr border bg-actr-secondary pr-8 text-[13px] leading-[20px] font-normal text-actr-fg transition-colors duration-150 cursor-pointer',
              'focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50',
              heightClass,
              leadingIcon ? 'pl-8' : 'pl-2.5',
              error
                ? 'border-actr-err-solid ring-1 ring-inset ring-actr-err-solid'
                : 'border-actr-input hover:border-actr-muted-text focus-visible:border-actr-accent focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-actr-accent',
              className
            )}
            {...props}
          >
            {children}
          </select>
          <ChevronDown
            className="pointer-events-none absolute right-2.5 h-3.5 w-3.5 text-actr-muted-text"
            aria-hidden="true"
          />
        </div>
        {error && (
          <p id={errorId} className="mt-1 text-[12px] leading-[16px] text-actr-err">
            {error}
          </p>
        )}
      </div>
    );
  }
);
Select.displayName = 'Select';

export { Select };
