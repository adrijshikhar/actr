import { ArrowLeft } from '@/components/animate-ui/icons/arrow-left';
import { Settings } from '@/components/animate-ui/icons/settings';
import { IconButton, ReloadButton } from '@/components/ui/button';
import { Dot } from '@/components/ui/controls';
import { useAppContext } from '@/context/AppContext';
import { cn } from '@/lib/utils';
import { PAGE_TITLES } from './TopBar';
import { useTopBarSlots } from './TopBarSlots';

export function PhoneTopBar() {
  const { activeTab, openSettings, isLoading, refreshAll, updateAvailable } = useAppContext();
  const { options } = useTopBarSlots();
  const { title, onBack, onReload } = options;

  return (
    <header className="shrink-0 border-b bg-background-200 pt-[env(safe-area-inset-top)] select-none">
      <div className={cn('flex h-14 items-center pr-1', onBack ? 'pl-1' : 'pl-4')}>
        {onBack && (
          <IconButton label="Back" icon={ArrowLeft} variant="tertiary" size="phone" onClick={onBack} />
        )}
        <h1 className={cn('min-w-0 flex-1 truncate text-gray-1000', onBack ? 'heading-16' : 'heading-20')}>
          {title ?? PAGE_TITLES[activeTab]}
        </h1>
        <ReloadButton variant="tertiary" size="phone" disabled={isLoading} onReload={onReload ?? refreshAll} />
        {!onBack && (
          <span className="relative">
            <IconButton label="Settings" icon={Settings} variant="tertiary" size="phone"
              aria-describedby={updateAvailable ? 'phone-update-mark' : undefined}
              onClick={() => openSettings('general')} />
            {updateAvailable && (
              <>
                <Dot tone="blue" className="pointer-events-none absolute right-2 top-2" />
                <span id="phone-update-mark" className="sr-only">update available</span>
              </>
            )}
          </span>
        )}
      </div>
    </header>
  );
}
