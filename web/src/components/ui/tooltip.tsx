import * as React from 'react';
import * as TooltipPrimitive from '@animate-ui/react/primitives/radix-ui/tooltip';
import { cn } from '@/lib/utils';

const HasProvider = React.createContext(false);

function TooltipProvider(props: React.ComponentProps<typeof TooltipPrimitive.Provider>) {
  return (
    <HasProvider.Provider value>
      <TooltipPrimitive.Provider {...props} />
    </HasProvider.Provider>
  );
}

const TooltipRoot = TooltipPrimitive.Root;
const TooltipTrigger = TooltipPrimitive.Trigger;

export interface TooltipContentProps
  extends React.ComponentPropsWithoutRef<typeof TooltipPrimitive.Content> {
  mode?: 'default' | 'explanation';
}

const TooltipContent = React.forwardRef<
  React.ComponentRef<typeof TooltipPrimitive.Content>,
  TooltipContentProps
>(({ className, sideOffset = 6, mode = 'default', ...props }, ref) => (
  <TooltipPrimitive.Portal>
    <TooltipPrimitive.Content
      ref={ref}
      sideOffset={mode === 'explanation' ? 8 : sideOffset}
      className={cn(
        'z-[70] rounded-md bg-gray-1000 px-3 py-2 text-background-100',
        mode === 'explanation'
          ? 'copy-13 w-[360px] max-w-[calc(100vw-32px)] text-left'
          : 'label-13',
        className
      )}
      {...props}
    />
  </TooltipPrimitive.Portal>
));
TooltipContent.displayName = TooltipPrimitive.Content.displayName;

export interface SimpleTooltipProps {
  content: React.ReactNode;
  mode?: 'default' | 'explanation';
  side?: 'top' | 'bottom' | 'left' | 'right';
  align?: 'start' | 'center' | 'end';
  children: React.ReactNode;
}

function Tooltip({
  content,
  mode = 'default',
  side = mode === 'explanation' ? 'bottom' : 'top',
  align = 'center',
  children,
}: SimpleTooltipProps) {
  const hasProvider = React.useContext(HasProvider);
  const root = (
    <TooltipRoot>
      <TooltipTrigger asChild>{children}</TooltipTrigger>
      <TooltipContent mode={mode} side={side} align={align}>
        {content}
      </TooltipContent>
    </TooltipRoot>
  );
  // Parts with a built-in tooltip must also work where no provider is above them.
  return hasProvider ? root : <TooltipProvider>{root}</TooltipProvider>;
}

export { TooltipProvider, TooltipRoot, TooltipTrigger, TooltipContent, Tooltip };
