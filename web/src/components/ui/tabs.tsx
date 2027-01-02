import * as React from 'react';
import * as TabsPrimitive from '@animate-ui/react/primitives/radix-ui/tabs';
import { cn } from '@/lib/utils';

const Tabs = TabsPrimitive.Root;

const TabsList = React.forwardRef<
  React.ComponentRef<typeof TabsPrimitive.List>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.List>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.List
    ref={ref}
    className={cn(
      // The library's gliding indicator is the underline: it copies the trigger, so it is coloured here.
      'flex select-none gap-6 px-4 [&>[data-slot=tabs-indicator]]:border-gray-1000',
      // The grey line is a background, so that the active tab's line can lie on it.
      'data-[orientation=horizontal]:h-11 md:data-[orientation=horizontal]:h-10',
      'data-[orientation=horizontal]:bg-[linear-gradient(to_top,var(--ds-gray-400)_1px,transparent_1px)]',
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
      'label-14 inline-flex cursor-pointer items-center gap-2 whitespace-nowrap border-b-2 border-transparent text-gray-900 transition-colors duration-150',
      'data-[orientation=horizontal]:h-full data-[orientation=horizontal]:pt-0.5',
      'hover:text-gray-1000 disabled:pointer-events-none disabled:opacity-50',
      'data-[state=active]:text-gray-1000',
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
      // The library brings a panel in blurred and shifted; only the fade is wanted.
      'filter-none! translate-none! data-[state=inactive]:hidden',
      className
    )}
    {...props}
  />
));
TabsContent.displayName = TabsPrimitive.Content.displayName;

export { Tabs, TabsList, TabsTrigger, TabsContent };
