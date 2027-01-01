import * as React from 'react';
import * as TabsPrimitive from '@radix-ui/react-tabs';
import { cn } from '@/lib/utils';

const Tabs = TabsPrimitive.Root;

const TabsList = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.List>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.List>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.List
    ref={ref}
    className={cn(
      'inline-flex min-h-[50px] md:min-h-0 md:h-9 items-center rounded-actr border border-actr-border bg-actr-secondary p-0.5 text-actr-muted-text select-none',
      className
    )}
    {...props}
  />
));
TabsList.displayName = TabsPrimitive.List.displayName;

const TabsTrigger = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.Trigger>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.Trigger
    ref={ref}
    className={cn(
      'inline-flex h-11 md:h-8 items-center justify-center gap-1.5 whitespace-nowrap rounded-actr-sm px-3 text-[12px] leading-[16px] font-medium transition-colors duration-150 cursor-pointer',
      'text-actr-muted-text hover:bg-actr-muted hover:text-actr-fg',
      'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-secondary',
      'disabled:pointer-events-none disabled:opacity-50',
      'data-[state=active]:bg-actr-surface data-[state=active]:text-actr-fg',
      className
    )}
    {...props}
  />
));
TabsTrigger.displayName = TabsPrimitive.Trigger.displayName;

const TabsContent = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Content>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.Content
    ref={ref}
    className={cn(
      'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-actr-accent focus-visible:ring-offset-2 focus-visible:ring-offset-actr-bg',
      className
    )}
    {...props}
  />
));
TabsContent.displayName = TabsPrimitive.Content.displayName;

export { Tabs, TabsList, TabsTrigger, TabsContent };
