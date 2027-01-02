import * as React from 'react';
import { AnimateIcon } from '@animate-ui/react/icons';
import { Slot } from 'radix-ui';
import { cva, type VariantProps } from 'class-variance-authority';
import { LoaderCircle } from '@/components/animate-ui/icons/loader-circle';
import { RefreshCw } from '@/components/animate-ui/icons/refresh-cw';
import { cn } from '@/lib/utils';
import { Tooltip } from './tooltip';

const PRIMARY = 'bg-gray-1000 text-background-100 hover:opacity-90';
const SECONDARY =
  'border border-gray-400 bg-background-100 text-gray-1000 hover:bg-gray-100 active:bg-gray-200';
const TERTIARY = 'bg-transparent text-gray-1000 hover:bg-gray-100 active:bg-gray-200';
const ERROR = 'bg-red-800 text-white hover:bg-red-700';
const SMALL = 'button-14 h-8 gap-1.5 rounded-md px-3';
const LARGE = 'button-16 h-10 gap-2 rounded-lg px-5';

const buttonVariants = cva(
  'hit-44 inline-flex select-none items-center justify-center whitespace-nowrap transition-colors duration-150 cursor-pointer disabled:pointer-events-none disabled:opacity-50',
  {
    variants: {
      variant: {
        primary: PRIMARY,
        secondary: SECONDARY,
        tertiary: TERTIARY,
        error: ERROR,
        // old names, remove when no view uses them
        default: PRIMARY,
        outline: SECONDARY,
        ghost: TERTIARY,
        danger: ERROR,
        destructive: ERROR,
        link: 'button-14 h-auto bg-transparent p-0 text-blue-900 hover:underline',
      },
      size: {
        small: SMALL,
        medium: 'button-14 h-9 gap-1.5 rounded-md px-4',
        large: LARGE,
        // old names, remove when no view uses them
        default: SMALL,
        sm: SMALL,
        lg: LARGE,
        phone: LARGE,
        icon: 'h-8 w-8 rounded-md p-0',
        'icon-phone': 'h-10 w-10 rounded-lg p-0',
        'icon-tiny': 'h-7 w-7 rounded-md p-0',
      },
    },
    defaultVariants: { variant: 'primary', size: 'medium' },
  }
);

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof buttonVariants> {
  asChild?: boolean;
  pending?: boolean;
  pendingLabel?: string;
}

// The invisible copy keeps the width while the button is pending.
function PendingContent({ label, children }: { label?: string; children: React.ReactNode }) {
  const layer = 'col-start-1 row-start-1 inline-flex items-center justify-center gap-1.5';
  return (
    <span className="inline-grid place-items-center">
      <span className={cn(layer, 'invisible')} aria-hidden="true">
        {children}
      </span>
      <span className={layer}>
        <LoaderCircle animate loop size={16} strokeWidth={1.5} className="shrink-0" aria-hidden="true" />
        {label ? <span>{label}</span> : children}
      </span>
    </span>
  );
}

const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  (
    { className, variant, size, asChild = false, pending = false, pendingLabel, disabled, children, type = 'button', ...props },
    ref
  ) => {
    const classes = cn(buttonVariants({ variant, size, className }));
    if (asChild) {
      return (
        <Slot.Root className={classes} ref={ref} {...props}>
          {children}
        </Slot.Root>
      );
    }
    // Hover plays the animated icons inside once; still icons stay still.
    return (
      <AnimateIcon animateOnHover asChild>
        <button
          type={type}
          ref={ref}
          disabled={disabled || pending}
          aria-busy={pending || undefined}
          className={classes}
          {...props}
        >
          {pending ? <PendingContent label={pendingLabel}>{children}</PendingContent> : children}
        </button>
      </AnimateIcon>
    );
  }
);
Button.displayName = 'Button';

/** A Lucide icon or an animated one from `components/animate-ui/icons`. */
export type ButtonIcon = React.ComponentType<{
  size?: number;
  strokeWidth?: number;
  className?: string;
  'aria-hidden'?: boolean | 'true';
}>;

export interface IconButtonProps
  extends Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, 'children'> {
  /** Accessible name and tooltip. */
  label: string;
  icon: ButtonIcon;
  variant?: ButtonProps['variant'];
  size?: 'default' | 'phone' | 'tiny';
  pending?: boolean;
}

const IconButton = React.forwardRef<HTMLButtonElement, IconButtonProps>(
  ({ label, icon: Icon, variant = 'secondary', size = 'default', pending = false, disabled, className, ...props }, ref) => {
    const pixels = size === 'phone' ? 20 : 16;
    return (
      <Tooltip content={label}>
        <Button
          ref={ref}
          variant={variant}
          size={size === 'default' ? 'icon' : `icon-${size}`}
          aria-label={label}
          aria-busy={pending || undefined}
          disabled={disabled || pending}
          className={cn('shrink-0', className)}
          {...props}
        >
          {pending ? (
            <LoaderCircle animate loop size={pixels} strokeWidth={36 / pixels} aria-hidden="true" />
          ) : (
            <Icon size={pixels} strokeWidth={36 / pixels} aria-hidden="true" />
          )}
        </Button>
      </Tooltip>
    );
  }
);
IconButton.displayName = 'IconButton';

export interface ReloadButtonProps
  extends Omit<IconButtonProps, 'label' | 'icon' | 'pending' | 'onClick'> {
  onReload: () => void | Promise<void>;
}

type ReloadIconProps = React.ComponentProps<ButtonIcon>;
const ReloadingContext = React.createContext(false);

// Turns while it loads, and finishes the turn it is in.
function ReloadIcon(props: ReloadIconProps) {
  const running = React.useContext(ReloadingContext);
  return <RefreshCw {...props} animation="rotate" animate={running} loop completeOnStop />;
}

function ReloadButton({ onReload, ...props }: ReloadButtonProps) {
  const [running, setRunning] = React.useState(false);
  // A ref, so that a second click in the same frame is also blocked.
  const runningRef = React.useRef(false);
  const handleClick = async () => {
    if (runningRef.current) return;
    runningRef.current = true;
    setRunning(true);
    try {
      await onReload();
    } finally {
      runningRef.current = false;
      setRunning(false);
    }
  };
  return (
    <ReloadingContext.Provider value={running}>
      <IconButton
        label="Reload"
        icon={ReloadIcon}
        onClick={() => void handleClick()}
        aria-busy={running || undefined}
        aria-disabled={running || undefined}
        {...props}
      />
    </ReloadingContext.Provider>
  );
}

export { Button, IconButton, ReloadButton, buttonVariants };
