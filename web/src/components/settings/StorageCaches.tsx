import { AdminOnly, useRole } from '@/components/ui/admin-only';
import { Skeleton, Toggle } from '@/components/ui/controls';
import { Row } from './SettingsRows';
import type { Storage } from './useStorage';

const NAME = 'Separate build caches for jobs';

function captionFor(separate: boolean | null): string {
  if (separate === null) return '';
  return separate
    ? 'New jobs use their own Go, npm and pnpm caches, not yours.'
    : 'Jobs use your own Go, npm and pnpm caches. When on, the first job takes longer.';
}

export function StorageCaches({ storage, onSaved }: { storage: Storage; onSaved: () => void }) {
  const { separate, switchFailed } = storage;
  const admin = useRole() === 'admin';
  const flip = async (next: boolean) => {
    if (await storage.switchCaches(next)) onSaved();
  };
  return (
    <Row
      name={NAME}
      caption={
        <>
          {captionFor(separate)}
          <span role="status" className="copy-13 block text-amber-900">{switchFailed ? 'Not saved. Try again.' : ''}</span>
        </>
      }
    >
      {separate === null
        ? <Skeleton className="h-4 w-7" />
        : (
          <AdminOnly allowed={admin}>
            <Toggle checked={separate} onCheckedChange={(next) => void flip(next)} aria-label={NAME} />
          </AdminOnly>
        )}
    </Row>
  );
}
