import * as React from 'react';
import { Button, type ButtonProps } from '@/components/ui/button';

/** Takes the focus when its confirmation opens. */
export function CancelButton(props: ButtonProps) {
  const ref = React.useRef<HTMLButtonElement | null>(null);
  // `autoFocus` is too early: the dialog below still traps the focus, and the drawer has its cross first.
  React.useEffect(() => {
    const timer = setTimeout(() => ref.current?.focus());
    return () => clearTimeout(timer);
  }, []);
  return <Button ref={ref} variant="secondary" {...props}>Cancel</Button>;
}
