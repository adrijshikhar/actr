import type * as React from 'react';
import { useOptionalAppContext } from '@/components/settings/useOptionalAppContext';
import { NameInTitle } from './name-in-title';

/** The server that a question names: '' while there is only this machine. */
export function useAskedServer(): string {
  const servers = useOptionalAppContext()?.servers;
  return servers?.others ? servers.label : '';
}

/** The other server that a command has to run on: '' for this machine. */
export function useOtherServer(): string {
  return useOptionalAppContext()?.servers?.chosen ?? '';
}

export interface ServerTitleProps {
  children: React.ReactNode;
  server: string;
  isPhone: boolean;
  end?: '?' | '';
}

export function ServerTitle({ children, server, isPhone, end = '?' }: ServerTitleProps) {
  if (!server) return <>{children}{end}</>;
  return (
    // The phone head cuts long titles; this one wraps.
    <span className="block whitespace-normal">
      {children} on <NameInTitle sheet={isPhone}>{server}</NameInTitle>{end}
    </span>
  );
}
