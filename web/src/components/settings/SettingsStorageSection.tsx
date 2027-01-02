import { Button } from '@/components/ui/button';
import { useAppContext } from '@/context/AppContext';
import { StorageCaches } from './StorageCaches';
import { StorageCleanUp } from './StorageCleanUp';
import { StorageLimits } from './StorageLimits';
import { useLimits } from './useLimits';
import { useStorage } from './useStorage';

function Unavailable({ isPhone, onRetry }: { isPhone: boolean; onRetry: () => void }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <p role="status" className="copy-14 text-gray-900">Not available right now.</p>
      <Button variant="secondary" size={isPhone ? 'large' : 'small'} className={isPhone ? 'w-full' : undefined} onClick={onRetry}>
        Try again
      </Button>
    </div>
  );
}

export function SettingsStorageSection({ isPhone }: { isPhone: boolean }) {
  const { pushToast, refreshAll } = useAppContext();
  const storage = useStorage(pushToast);
  const limits = useLimits(pushToast, refreshAll, {
    shown: storage.status?.separate_caches === true,
    bytes: storage.status?.items.find((item) => item.id === 'build_caches')?.bytes ?? 0,
  });
  if (storage.unavailable && limits.unavailable) {
    return <Unavailable isPhone={isPhone} onRetry={() => { storage.retry(); limits.retry(); }} />;
  }
  return (
    <>
      {storage.unavailable
        ? <Unavailable isPhone={isPhone} onRetry={storage.retry} />
        : <StorageCleanUp storage={storage} isPhone={isPhone} />}
      {!storage.unavailable && <StorageCaches storage={storage} onSaved={limits.reloadCache} />}
      {limits.unavailable
        ? <Unavailable isPhone={isPhone} onRetry={limits.retry} />
        : <StorageLimits limits={limits} isPhone={isPhone} />}
    </>
  );
}
