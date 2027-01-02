import type * as React from 'react';
import { Note } from './note';

function Command({ children }: { children: React.ReactNode }) {
  return <code className="label-13-mono whitespace-nowrap text-gray-1000">{children}</code>;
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
        Open the dashboard once as <code className="label-13-mono break-all text-gray-1000">{tokenUrl}</code>
      </p>
      <p>
        No token? On that computer, run <Command>actr web stop</Command> and then{' '}
        <Command>actr web start</Command>
      </p>
    </Note>
  );
}
