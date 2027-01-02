import * as React from 'react';
import { AdminOnly, useRole } from '@/components/ui/admin-only';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/controls';
import { Input } from '@/components/ui/input';
import { cn } from '@/lib/utils';
import { LIMIT_FIELDS, type Limits } from './useLimits';

function Fields({ limits, isPhone }: { limits: Limits; isPhone: boolean }) {
  const id = React.useId();
  return (
    <div className="flex flex-wrap items-start gap-2 py-3">
      {LIMIT_FIELDS.map(({ key, label, unit, max }) => (
        <div key={key} className="flex min-w-[128px] flex-1 flex-col gap-2">
          <label htmlFor={`${id}-${key}`} className="label-13 text-gray-900">{label}</label>
          {limits.draft ? (
            <Input
              id={`${id}-${key}`}
              inputMode="numeric"
              autoComplete="off"
              sizeVariant={isPhone ? 'large' : 'small'}
              className={cn('pr-12 tabular-nums', isPhone && 'min-h-11')}
              value={limits.draft[key]}
              readOnly={limits.saving}
              error={limits.errorOf(key, max)}
              trailingElement={<span className="label-14 pointer-events-none mr-1 text-gray-900">{unit}</span>}
              onChange={(event) => limits.edit(key, event.target.value)}
            />
          ) : (
            <Skeleton className={isPhone ? 'h-11' : 'h-8'} />
          )}
        </div>
      ))}
    </div>
  );
}

function Footer({ limits, isPhone }: { limits: Limits; isPhone: boolean }) {
  const line = React.useRef<HTMLParagraphElement>(null);
  const admin = useRole() === 'admin';
  const save = async () => {
    // The button is disabled from here on.
    line.current?.focus();
    await limits.save();
  };
  // What a save answered goes before the warning, which stays true after a failed save.
  const warning = limits.result ? '' : limits.warning;
  return (
    <div className={cn('flex min-h-12 gap-3 py-2', isPhone ? 'flex-col' : 'items-center')}>
      <p ref={line} role="status" tabIndex={-1} className={cn('copy-13 min-w-0 flex-1', warning ? 'text-amber-900' : 'text-gray-900')}>
        {limits.saving ? <span className="sr-only">Saving…</span> : warning || limits.result}
      </p>
      <AdminOnly allowed={admin}>
        <Button
          size={isPhone ? 'large' : 'small'}
          className={isPhone ? 'w-full' : undefined}
          disabled={!limits.changed}
          pending={limits.saving}
          pendingLabel="Saving…"
          onClick={() => void save()}
        >
          Save changes
        </Button>
      </AdminOnly>
    </div>
  );
}

export function StorageLimits({ limits, isPhone }: { limits: Limits; isPhone: boolean }) {
  return (
    <div>
      <div className="mb-3 flex flex-wrap items-baseline justify-between gap-x-3">
        <h4 className="heading-14 text-gray-1000">Keep at most</h4>
        <span className="copy-13 text-gray-900">Above a limit, the oldest runs are deleted.</span>
      </div>
      <div className="divide-y divide-gray-400">
        <Fields limits={limits} isPhone={isPhone} />
        <Footer limits={limits} isPhone={isPhone} />
      </div>
      {limits.restartNeeded && (
        <p role="status" className="copy-13 mt-2 text-amber-900">Restart the daemon, so that it uses the new limits.</p>
      )}
    </div>
  );
}
