import * as React from 'react';
import { Slot } from '@radix-ui/react-slot';
import { cva, type VariantProps } from 'class-variance-authority';
import { LoaderCircle } from 'lucide-react';
import { cn } from '@/lib/utils';

const buttonVariants = cva(
  'inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-actr font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-bg disabled:pointer-events-none disabled:opacity-50 cursor-pointer select-none',
  {
    variants: {
      variant: {
        primary: 'bg-actr-primary-fill text-actr-primary-fg hover:opacity-90 active:opacity-90',
        outline:
          'border border-actr-border-strong bg-actr-surface text-actr-fg hover:bg-actr-muted active:bg-actr-muted',
        ghost:
          'bg-transparent text-actr-muted-text hover:bg-actr-muted hover:text-actr-fg active:bg-actr-muted',
        danger: 'bg-actr-err-fill text-white hover:bg-actr-err-fill-hover active:bg-actr-err-fill-hover',
        // Temporary Phase 2 compatibility aliases
        default: 'bg-actr-primary-fill text-actr-primary-fg hover:opacity-90 active:opacity-90',
        destructive:
          'bg-actr-err-fill text-white hover:bg-actr-err-fill-hover active:bg-actr-err-fill-hover',
        secondary:
          'border border-actr-border-strong bg-actr-surface text-actr-fg hover:bg-actr-muted active:bg-actr-muted',
        link: 'bg-transparent text-actr-accent-text hover:underline p-0 h-auto',
      },
      size: {
        default: 'h-8 px-3 text-[12px] leading-[16px]',
        phone: 'h-11 px-4 text-[13px] leading-[20px]',
        icon: 'h-8 w-8 p-0',
        'icon-phone': 'h-11 w-11 p-0',
        // Temporary Phase 2 compatibility aliases
        sm: 'h-8 px-3 text-[12px] leading-[16px]',
        lg: 'h-10 px-4 text-[13px] leading-[20px]',
      },
    },
    defaultVariants: {
      variant: 'primary',
      size: 'default',
    },
  }
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
  pending?: boolean;
  pendingLabel?: string;
}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  (
    {
      className,
      variant,
      size,
      asChild = false,
      pending = false,
      pendingLabel,
      disabled,
      children,
      type = 'button',
      ...props
    },
    ref
  ) => {
    if (asChild) {
      return (
        <Slot className={cn(buttonVariants({ variant, size, className }))} ref={ref} {...props}>
          {children}
        </Slot>
      );
    }

    return (
      <button
        type={type}
        ref={ref}
        disabled={disabled || pending}
        aria-busy={pending || undefined}
        className={cn(buttonVariants({ variant, size, className }))}
        {...props}
      >
        {pending ? (
          <span className="inline-grid place-items-center">
            <span className="col-start-1 row-start-1 invisible inline-flex items-center justify-center gap-1.5" aria-hidden="true">
              {children}
            </span>
            <span className="col-start-1 row-start-1 inline-flex items-center justify-center gap-1.5">
              <LoaderCircle className="h-3.5 w-3.5 animate-spin flex-shrink-0" aria-hidden="true" />
              {pendingLabel ? <span>{pendingLabel}</span> : children}
            </span>
          </span>
        ) : (
          children
        )}
      </button>
    );
  }
);
Button.displayName = 'Button';

export { Button, buttonVariants };
