import * as React from 'react';
import { cn } from '@/lib/utils';
import { FieldError, fieldSizeClass, type FieldSize } from './field';

export interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {
  error?: string;
  sizeVariant?: FieldSize;
  leadingIcon?: React.ReactNode;
  trailingElement?: React.ReactNode;
}

const Input = React.forwardRef<HTMLInputElement, InputProps>(
  ({ className, error, sizeVariant, leadingIcon, trailingElement, id, ...props }, ref) => {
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
          <input
            ref={ref}
            id={fieldId}
            aria-invalid={Boolean(error) || undefined}
            aria-describedby={errorId}
            className={cn(
              'field w-full px-[11px]',
              fieldSizeClass(sizeVariant),
              leadingIcon && 'pl-[35px]',
              trailingElement && 'pr-9',
              className
            )}
            {...props}
          />
          {trailingElement && <div className="absolute right-1.5 flex items-center">{trailingElement}</div>}
        </div>
        <FieldError id={errorId} error={error} />
      </div>
    );
  }
);
Input.displayName = 'Input';

export { Input };
