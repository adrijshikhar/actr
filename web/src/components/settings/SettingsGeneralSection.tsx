import * as React from 'react';
import { Monitor, Moon, Sun } from 'lucide-react';
import { SegmentedControl, Switch, type SegmentedOption } from '@/components/ui/controls';
import type { LogTimeMode } from '@/lib/format';
import type { ThemePreference } from '@/lib/theme';
import { cn } from '@/lib/utils';
import {
  getNotificationPermission,
  getStoredFailAlerts,
  requestFailAlertsPermission,
  setStoredFailAlerts,
} from './preferences';

export interface SettingsGeneralSectionProps {
  theme: ThemePreference;
  setTheme: (next: ThemePreference) => void;
  logTimes: LogTimeMode;
  setLogTimes: (next: LogTimeMode) => void;
  isPhone?: boolean;
}

const THEME_OPTIONS: SegmentedOption<ThemePreference>[] = [
  { value: 'light', label: 'Light', icon: <Sun className="h-3.5 w-3.5" aria-hidden="true" /> },
  { value: 'dark', label: 'Dark', icon: <Moon className="h-3.5 w-3.5" aria-hidden="true" /> },
  { value: 'system', label: 'System', icon: <Monitor className="h-3.5 w-3.5" aria-hidden="true" /> },
];

const LOG_TIME_OPTIONS: SegmentedOption<LogTimeMode>[] = [
  { value: 'local', label: 'Local' },
  { value: 'utc', label: 'UTC' },
];

function SettingRow({
  title,
  caption,
  control,
  footnote,
  isPhone,
}: {
  title: string;
  caption: string;
  control: React.ReactNode;
  footnote?: React.ReactNode;
  isPhone?: boolean;
}) {
  return (
    <div className={cn('px-4 py-3', isPhone && 'min-h-[44px]')}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 flex-1">
          <div className="text-[13px] leading-[20px] font-medium text-actr-heading">{title}</div>
          <div className="text-[12px] leading-[16px] text-actr-muted-text">{caption}</div>
        </div>
        <div className="flex-shrink-0">{control}</div>
      </div>
      {footnote}
    </div>
  );
}

function FailAlertsRow({ isPhone }: { isPhone: boolean }) {
  const [failAlerts, setFailAlerts] = React.useState(
    () => getStoredFailAlerts() && getNotificationPermission() === 'granted'
  );
  const [alertNotice, setAlertNotice] = React.useState<string | null>(null);
  React.useEffect(() => {
    if (getStoredFailAlerts() && getNotificationPermission() !== 'granted') {
      setStoredFailAlerts(false);
    }
  }, []);

  const handleAlertsChange = async (next: boolean) => {
    if (!next) {
      setStoredFailAlerts(false);
      setFailAlerts(false);
      setAlertNotice(null);
      return;
    }
    const result = await requestFailAlertsPermission();
    setFailAlerts(result.enabled);
    if (result.blocked) setAlertNotice('Blocked in the browser settings.');
    else if (result.unsupported) setAlertNotice('Notifications are unavailable in this browser.');
    else setAlertNotice(null);
  };

  return (
    <SettingRow
      isPhone={isPhone}
      title="Alert me when a run fails"
      caption="Shows a browser notification when this page is in the background."
      control={
        <div className={cn('inline-flex items-center', isPhone && 'min-h-[44px]')}>
          <Switch
            aria-label="Alert me when a run fails"
            checked={failAlerts}
            onCheckedChange={(checked) => void handleAlertsChange(checked)}
          />
        </div>
      }
      footnote={
        alertNotice ? (
          <p className="mt-1.5 text-[12px] leading-[16px] text-actr-warn" role="status">
            {alertNotice}
          </p>
        ) : null
      }
    />
  );
}

export function SettingsGeneralSection({
  theme,
  setTheme,
  logTimes,
  setLogTimes,
  isPhone = false,
}: SettingsGeneralSectionProps) {
  return (
    <section aria-labelledby="settings-general-heading" className="space-y-3">
      <h3 id="settings-general-heading" className="text-[15px] leading-[22px] font-semibold text-actr-heading">
        General
      </h3>
      <div className="divide-y divide-actr-border rounded-actr border border-actr-border">
        <SettingRow
          isPhone={isPhone}
          title="Theme"
          caption="System follows this device."
          control={
            <SegmentedControl
              aria-label="Theme"
              value={theme}
              options={THEME_OPTIONS}
              onValueChange={setTheme}
            />
          }
        />
        <SettingRow
          isPhone={isPhone}
          title="Log times"
          caption="Runners write log times in UTC."
          control={
            <SegmentedControl
              aria-label="Log times"
              value={logTimes}
              options={LOG_TIME_OPTIONS}
              onValueChange={setLogTimes}
            />
          }
        />
        <FailAlertsRow isPhone={isPhone} />
      </div>
    </section>
  );
}
