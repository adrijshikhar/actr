import * as React from 'react';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/controls';
import { Note } from '@/components/ui/note';
import type { AppContextValue } from '@/context/AppContext';
import type { UpdateStatus } from '@/lib/settings-api';
import { Group, Row } from './SettingsRows';
import { AutomaticUpdates, BlockedRows, ReleaseRows } from './SettingsUpdatesRows';
import { useOptionalAppContext } from './useOptionalAppContext';

/** When a button goes away under the focus, the first row of the section takes it. */
function useKeptFocus(view: string) {
  const root = React.useRef<HTMLDivElement>(null);
  const inside = React.useRef(false);
  React.useEffect(() => {
    const section = root.current;
    if (!inside.current || !section || section.contains(document.activeElement)) return;
    section.querySelector<HTMLElement>('[role="status"]')?.focus();
  }, [view]);
  const onBlur = (e: React.FocusEvent) => {
    // A removed button blurs to nothing; only a move elsewhere counts as leaving.
    if (e.relatedTarget && !e.currentTarget.contains(e.relatedTarget)) inside.current = false;
  };
  return { ref: root, onFocus: () => { inside.current = true; }, onBlur };
}

function NotLoaded({ failed, isPhone, onRetry }: { failed: boolean; isPhone: boolean; onRetry: () => void }) {
  if (!failed) {
    return (
      <div aria-busy="true" aria-label="Loading updates" className="flex flex-col gap-2">
        <Skeleton className="h-16 w-full" />
        <Skeleton className="h-16 w-full" />
      </div>
    );
  }
  return (
    <Group>
      <Row name="Not available right now." stack={isPhone}>
        <Button variant="secondary" size={isPhone ? 'large' : 'small'} className={isPhone ? 'w-full' : undefined} onClick={onRetry}>
          Try again
        </Button>
      </Row>
    </Group>
  );
}

function Content({ app, update, isPhone }: { app: AppContextValue; update: UpdateStatus; isPhone: boolean }) {
  const { blocked } = update;
  const running = update.state === 'installing' || update.state === 'restarting' || app.updateAway !== '';
  if (blocked === 'development') return <BlockedRows update={update} isPhone={isPhone} />;
  return (
    <>
      <ReleaseRows app={app} update={update} isPhone={isPhone} running={running} />
      {blocked
        ? update.available && <BlockedRows update={update} isPhone={isPhone} />
        : <AutomaticUpdates update={update} isPhone={isPhone} disabled={running} onChange={app.setUpdatePolicy} />}
    </>
  );
}

export function SettingsUpdatesSection({ isPhone }: { isPhone: boolean }) {
  const app = useOptionalAppContext();
  const update = app?.update;
  const reload = app?.reloadUpdate;
  React.useEffect(() => { void reload?.(); }, [reload]);
  const focus = useKeptFocus(`${update?.state} ${update?.available} ${app?.updateAway}`);

  if (!app) return null;
  return (
    <div {...focus} className="flex flex-col gap-6">
      {app.updateError && <Note tone="red" filled>{app.updateError}</Note>}
      {update
        ? <Content app={app} update={update} isPhone={isPhone} />
        : <NotLoaded failed={app.updateFailed} isPhone={isPhone} onRetry={() => void app.reloadUpdate()} />}
    </div>
  );
}
