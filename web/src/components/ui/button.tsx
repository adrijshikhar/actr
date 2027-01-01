import * as React from 'react';
import { Slot } from '@radix-ui/react-slot';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/utils';

const buttonVariants = cva(
  'inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-geist text-[13px] font-medium transition-colors duration-100 focus-visible:outline-2 focus-visible:outline-ring focus-visible:outline-offset-2 disabled:pointer-events-none disabled:opacity-50 cursor-pointer select-none',
  {
    variants: {
      variant: {
        primary:
          'bg-accent-fill text-accent-on-fill hover:opacity-90 active:scale-[0.99]',
        default:
          'bg-accent-fill text-accent-on-fill hover:opacity-90 active:scale-[0.99]',
        destructive:
          'bg-status-err-fill text-accent-on-fill hover:opacity-90 active:scale-[0.99]',
        outline:
          'border border-input bg-surface-1 text-foreground hover:bg-surface-2 hover:border-border-strong active:scale-[0.99]',
        secondary:
          'bg-surface-2 text-foreground border border-border-strong hover:bg-surface-3 active:scale-[0.99]',
        ghost:
          'text-foreground-secondary hover:text-foreground hover:bg-surface-2',
        link:
          'text-accent-foreground underline-offset-4 hover:underline',
      },
      size: {
        default: 'h-[var(--control-height)] px-3.5',
        sm: 'h-7 px-2.5 text-xs',
        lg: 'h-9 px-5 text-sm',
        icon: 'h-[var(--control-height)] w-[var(--control-height)] p-0',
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
}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, asChild = false, ...props }, ref) => {
    const Comp = asChild ? Slot : 'button';
    return (
      <Comp
        className={cn(buttonVariants({ variant, size, className }))}
        ref={ref}
        {...props}
      />
    );
  }
);
Button.displayName = 'Button';

export { Button, buttonVariants };
