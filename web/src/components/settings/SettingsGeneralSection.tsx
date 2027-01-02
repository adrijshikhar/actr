import * as React from 'react';
import { Button } from '@/components/ui/button';
import { Switch, Toggle, type SwitchOption } from '@/components/ui/controls';
import type { LogTimeMode } from '@/lib/format';
import { isLoggedIn, logOut } from '@/lib/session';
import type { ThemePreference } from '@/lib/theme';
import {
  getNotificationPermission,
  getStoredFailAlerts,
  requestFailAlertsPermission,
  setStoredFailAlerts,
} from './preferences';
import { Group, Row } from './SettingsRows';

export interface SettingsGeneralSectionProps {
  theme: ThemePreference;
  setTheme: (next: ThemePreference) => void;
  logTimes: LogTimeMode;
  setLogTimes: (next: LogTimeMode) => void;
  isPhone?: boolean;
}

const THEME_OPTIONS: SwitchOption<ThemePreference>[] = [
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
  { value: 'system', label: 'System' },
];

const LOG_TIME_OPTIONS: SwitchOption<LogTimeMode>[] = [
  { value: 'local', label: 'Local' },
  { value: 'utc', label: 'UTC' },
];

function FailAlertsRow() {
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

  const caption = (
    <>
      Shows a browser notification when this page is in the background.
      {alertNotice && <span className="block text-amber-900" role="status">{alertNotice}</span>}
    </>
  );

  return (
    <Row name="Alert me when a run fails" caption={caption}>
      <Toggle
        aria-label="Alert me when a run fails"
        checked={failAlerts}
        onCheckedChange={(checked) => void handleAlertsChange(checked)}
      />
    </Row>
  );
}

export function SettingsGeneralSection({ theme, setTheme, logTimes, setLogTimes, isPhone = false }: SettingsGeneralSectionProps) {
  const switchClass = isPhone ? 'h-10 w-full' : 'w-60';
  return (
    <Group>
      <Row name="Theme" caption="System follows this device." stack={isPhone}>
        <Switch aria-label="Theme" className={switchClass} value={theme} options={THEME_OPTIONS} onValueChange={setTheme} />
      </Row>
      <Row name="Log times" caption="Runners write log times in UTC." stack={isPhone}>
        <Switch aria-label="Log times" className={switchClass} value={logTimes} options={LOG_TIME_OPTIONS} onValueChange={setLogTimes} />
      </Row>
      <FailAlertsRow />
      {isLoggedIn() && (
        <Row name="This browser" caption="Logged in for up to 30 days.">
          <Button variant="secondary" size={isPhone ? 'large' : 'small'} onClick={() => void logOut()}>
            Log out
          </Button>
        </Row>
      )}
    </Group>
  );
}
