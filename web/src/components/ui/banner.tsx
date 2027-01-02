import type * as React from 'react';
import { Note } from './note';

function Command({ children }: { children: React.ReactNode }) {
  return <code className="label-13-mono break-all text-gray-1000">{children}</code>;
}

export interface AccessTokenBannerProps {
  origin?: string;
  className?: string;
}

export function AccessTokenBanner({ origin, className }: AccessTokenBannerProps) {
  const browserOrigin = origin ?? (typeof window !== 'undefined' ? window.location.origin : '');
  const tokenUrl = browserOrigin ? `${browserOrigin}/?token=YOUR_TOKEN` : '/?token=YOUR_TOKEN';

  return (
    <Note tone="red" filled title="Access token needed" className={className}>
      <p>
        Open the dashboard once as{' '}
        <span className="block md:inline"><Command>{tokenUrl}</Command></span>
      </p>
      <p className="mt-2 md:mt-0">
        Your token is <Command>auth_token</Command> in the config file or <Command>ACTR_WEB_TOKEN</Command>. If you set neither, run{' '}
        <Command>actr web stop</Command> and then <Command>actr web start</Command> on that computer. It prints a new one.
      </p>
    </Note>
  );
}
