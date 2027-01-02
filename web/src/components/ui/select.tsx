import * as React from 'react';
import { ChevronDown } from '@/components/animate-ui/icons/chevron-down';
import { cn } from '@/lib/utils';
import { FieldError, fieldSizeClass, type FieldSize } from './field';

export interface SelectProps extends React.SelectHTMLAttributes<HTMLSelectElement> {
  error?: string;
  sizeVariant?: FieldSize;
  leadingIcon?: React.ReactNode;
}

const Select = React.forwardRef<HTMLSelectElement, SelectProps>(
  ({ className, error, sizeVariant, leadingIcon, children, id, ...props }, ref) => {
    const fallbackId = React.useId();
    const fieldId = id ?? fallbackId;
    const errorId = error ? `${fieldId}-error` : undefined;

    return (
      <div className="w-full">
        <div className="relative flex items-center">
          {leadingIcon && (
            <span className="pointer-events-none absolute left-3 flex items-center text-gray-900">
              {leadingIcon}
            </span>
          )}
          <select
            ref={ref}
            id={fieldId}
            aria-invalid={Boolean(error) || undefined}
            aria-describedby={errorId}
            className={cn(
              'field w-full cursor-pointer appearance-none truncate pl-[11px] pr-9',
              fieldSizeClass(sizeVariant),
              leadingIcon && 'pl-[35px]',
              className
            )}
            {...props}
          >
            {children}
          </select>
          <ChevronDown
            size={16}
            strokeWidth={1.5}
            className="pointer-events-none absolute right-3 text-gray-900"
            aria-hidden="true"
          />
        </div>
        <FieldError id={errorId} error={error} />
      </div>
    );
  }
);
Select.displayName = 'Select';

export { Select };
