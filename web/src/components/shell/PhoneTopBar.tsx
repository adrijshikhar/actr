import { ArrowLeft } from '@/components/animate-ui/icons/arrow-left';
import { Settings } from '@/components/animate-ui/icons/settings';
import { IconButton, ReloadButton } from '@/components/ui/button';
import { Dot } from '@/components/ui/controls';
import { useAppContext } from '@/context/AppContext';
import { cn } from '@/lib/utils';
import { PhoneServerSwitch } from './PhoneServerSheet';
import { PAGE_TITLES } from './TopBar';
import { useTopBarSlots } from './TopBarSlots';

export function PhoneTopBar() {
  const { activeTab, openSettings, isLoading, refreshAll, updateAvailable } = useAppContext();
  const { options } = useTopBarSlots();
  const { title, sub, onBack, onReload } = options;

  return (
    <header className="shrink-0 bg-background-200 pt-[env(safe-area-inset-top)] select-none">
      <div className={cn('flex h-14 items-center border-b pr-1 pt-px', onBack ? 'pl-1' : 'pl-4')}>
        {onBack && (
          <IconButton label="Back" icon={ArrowLeft} variant="tertiary" size="phone" onClick={onBack} />
        )}
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <h1 className={cn('truncate text-gray-1000', sub ? 'heading-14' : 'heading-16')}>
            {title ?? PAGE_TITLES[activeTab]}
          </h1>
          {sub && <p className="label-12 truncate text-gray-900">{sub}</p>}
        </div>
        {!onBack && <PhoneServerSwitch />}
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
