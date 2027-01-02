import * as React from 'react';
import { Trash2 } from 'lucide-react';
import { CancelButton } from '@/components/dialogs/CancelButton';
import { AdminOnly, useRole } from '@/components/ui/admin-only';
import { Button } from '@/components/ui/button';
import { Checkbox, Skeleton } from '@/components/ui/controls';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { ServerTitle, useAskedServer } from '@/components/ui/server-title';
import { formatBytes } from '@/lib/format';
import type { StorageItem, StorageItemId } from '@/lib/settings-api';
import { cn } from '@/lib/utils';
import type { Storage } from './useStorage';

const ROWS: { id: StorageItemId; name: string; caption: string }[] = [
  { id: 'job_folders', name: 'Job folders', caption: 'Code and build files of finished jobs.' },
  { id: 'actions', name: 'Downloaded actions', caption: 'Downloaded again when a job needs them.' },
  { id: 'tools', name: 'Tools', caption: 'Node, Go and others. The next job has to download them.' },
  { id: 'build_caches', name: 'Build caches', caption: 'Downloads and build results of Go, npm and pnpm. The next job takes longer.' },
  { id: 'daemon_log', name: 'Daemon log', caption: 'Shows why the daemon failed. Deleted for good.' },
];

const BLOCKED = { jobs_running: 'Not while jobs run.', daemon_unknown: 'The daemon does not answer.' } as const;

function captionFor(row: (typeof ROWS)[number], status: Storage['status'], item: StorageItem | undefined, measuring: boolean): string {
  if (item?.blocked) return BLOCKED[item.blocked];
  if (item && item.bytes === 0 && !measuring) return 'Nothing to clean up.';
  return row.id === 'build_caches' && status?.separate_caches === false
    ? 'Jobs no longer use these files. You can delete them.'
    : row.caption;
}

function ItemRow({ row, storage, measuring }: { row: (typeof ROWS)[number]; storage: Storage; measuring: boolean }) {
  const admin = useRole() === 'admin';
  const item = storage.status?.items.find((other) => other.id === row.id);
  const disabled = storage.running || measuring || !item || Boolean(item.blocked) || item.bytes === 0;
  const checked = storage.running
    ? (storage.status?.clean_up?.items ?? storage.chosen).includes(row.id)
    : !measuring && storage.selected.some((other) => other.id === row.id);
  const caption = captionFor(row, storage.status, item, measuring);
  const size = measuring ? '' : formatBytes(item?.bytes);
  const off = disabled && !storage.running && !measuring;
  return (
    <label className={cn('flex min-h-16 items-center gap-3 py-1.5', !disabled && 'cursor-pointer')}>
      <AdminOnly allowed={admin}>
        <Checkbox
          checked={checked}
          disabled={disabled}
          onCheckedChange={() => storage.toggle(row.id)}
          aria-label={[row.name, size, caption].filter(Boolean).join(', ')}
        />
      </AdminOnly>
      <span className="min-w-0 flex-1">
        <span className={cn('label-14 block font-medium', off ? 'text-gray-700' : 'text-gray-1000')}>{row.name}</span>
        <span className="copy-13 block text-gray-900">{caption}</span>
      </span>
      {measuring ? (
        <Skeleton className="h-4 w-14 shrink-0" />
      ) : (
        <span className={cn('label-14 shrink-0 tabular-nums', off ? 'text-gray-700' : 'text-gray-1000')}>{size}</span>
      )}
    </label>
  );
}

function ConfirmLog({ open, isPhone, onClose, onConfirm }: { open: boolean; isPhone: boolean; onClose: () => void; onConfirm: () => void }) {
  const admin = useRole() === 'admin';
  const size = isPhone ? 'large' : 'medium';
  const server = useAskedServer();
  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open={open}
      onOpenChange={(next) => { if (!next) onClose(); }}
      title={<ServerTitle server={server} isPhone={isPhone}>Empty the daemon log</ServerTitle>}
      footer={
        <>
          <CancelButton size={size} onClick={onClose} />
          <AdminOnly allowed={admin}>
            <Button variant="error" size={size} onClick={() => { onClose(); onConfirm(); }}>Clean up</Button>
          </AdminOnly>
        </>
      }
    >
      <p className="copy-14 text-gray-900">It shows why the daemon failed. This cannot be undone.</p>
    </ResponsiveDialog>
  );
}

function statusText(storage: Storage): string {
  if (storage.running) return 'Cleaning up…';
  const { result } = storage;
  if (!result) return 'Running jobs keep their files.';
  return result.description ? `${result.title}. ${result.description}` : result.title;
}

function notDeletedText(count: number): string {
  return count === 1
    ? '1 folder could not be deleted. It belongs to another user or is in use.'
    : `${count} folders could not be deleted. They belong to another user or are in use.`;
}

function Footer({ storage, measuring, isPhone }: { storage: Storage; measuring: boolean; isPhone: boolean }) {
  const [asking, setAsking] = React.useState(false);
  const admin = useRole() === 'admin';
  const line = React.useRef<HTMLParagraphElement>(null);
  const sum = storage.selected.reduce((total, item) => total + item.bytes, 0);
  const send = () => {
    void storage.cleanUp();
    // The button is disabled now. After the dialog has given the focus back.
    setTimeout(() => line.current?.focus());
  };
  const click = () => (storage.selected.some((item) => item.id === 'daemon_log') ? setAsking(true) : send());
  return (
    <div className={cn('flex gap-3 pt-4', isPhone ? 'flex-col' : 'items-center')}>
      <p ref={line} role="status" tabIndex={-1} className={cn('copy-13 min-w-0 flex-1 text-gray-900', !isPhone && '-my-0.5')}>{statusText(storage)}</p>
      <AdminOnly allowed={admin}>
        <Button
          variant="secondary"
          size={isPhone ? 'large' : 'small'}
          className={isPhone ? 'w-full' : undefined}
          disabled={measuring || sum === 0}
          pending={storage.running}
          pendingLabel="Cleaning up…"
          onClick={click}
        >
          <Trash2 className="h-4 w-4" strokeWidth={1.5} aria-hidden="true" />
          <span>{sum > 0 && !measuring ? `Clean up ${formatBytes(sum)}` : 'Clean up'}</span>
        </Button>
      </AdminOnly>
      <ConfirmLog open={asking} isPhone={isPhone} onClose={() => setAsking(false)} onConfirm={send} />
    </div>
  );
}

export function StorageCleanUp({ storage, isPhone }: { storage: Storage; isPhone: boolean }) {
  const { status } = storage;
  // Hidden while empty; once shown it stays, so that the switch below does not jump.
  const [hasCaches, setHasCaches] = React.useState(false);
  const cacheBytes = status?.items.find((item) => item.id === 'build_caches')?.bytes ?? 0;
  if (!hasCaches && cacheBytes > 0) setHasCaches(true);
  const rows = ROWS.filter((row) => row.id !== 'build_caches' || hasCaches);
  // Not `scanned_at` alone: the scan after a clean-up has none, but keeps the old sizes.
  const measuring = !status || (!status.scanned_at && status.total_bytes === 0);
  return (
    <div>
      <div className="mb-3 flex items-baseline justify-between gap-3">
        <h4 className="heading-14 text-gray-1000">Clean up files</h4>
        <span className="label-13 tabular-nums text-gray-900">
          {measuring ? 'Measuring…' : `${formatBytes(status.total_bytes)} in use`}
        </span>
      </div>
      <div className="divide-y divide-gray-400">
        {rows.map((row) => <ItemRow key={row.id} row={row} storage={storage} measuring={measuring} />)}
        <Footer storage={storage} measuring={measuring} isPhone={isPhone} />
      </div>
      {storage.notDeleted > 0 && (
        <p role="status" className="copy-13 mt-4 text-amber-900">{notDeletedText(storage.notDeleted)}</p>
      )}
    </div>
  );
}
