import * as React from 'react';
import { ExternalLink } from 'lucide-react';
import { CancelButton } from '@/components/dialogs/CancelButton';
import { AdminOnly, useRole } from '@/components/ui/admin-only';
import { Button, type ButtonProps } from '@/components/ui/button';
import { CommandBox } from '@/components/ui/controls';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { Select } from '@/components/ui/select';
import { ServerTitle, useAskedServer } from '@/components/ui/server-title';
import type { AppContextValue } from '@/context/AppContext';
import { formatRelativeTime } from '@/lib/format';
import type { UpdatePolicy, UpdateStatus } from '@/lib/settings-api';
import { cn } from '@/lib/utils';
import { Group, Row } from './SettingsRows';

interface ViewProps {
  app: AppContextValue;
  update: UpdateStatus;
  isPhone: boolean;
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

// Every action here changes something.
function Action({ isPhone, ...props }: ButtonProps & { isPhone: boolean }) {
  const admin = useRole() === 'admin';
  return (
    <AdminOnly allowed={admin}>
      <Button size={isPhone ? 'large' : 'small'} className={isPhone ? 'w-full' : undefined} {...props} />
    </AdminOnly>
  );
}

/** The row that is announced and that takes the focus. */
function Status({ children }: { children: React.ReactNode }) {
  return <div role="status" tabIndex={-1}>{children}</div>;
}

function Updating({ update, lost }: { update: UpdateStatus; lost: boolean }) {
  return (
    <Group>
      <Status>
        {lost ? (
          <Row name="The dashboard did not come back. Run actr web status on that computer." />
        ) : (
          <div className="pb-3">
            <Row name={`Updating to v${update.latest}`} caption="The dashboard comes back by itself." />
            <div role="progressbar" aria-label="Updating" className="h-1 w-full animate-pulse rounded-full bg-blue-700" />
          </div>
        )}
      </Status>
    </Group>
  );
}

function Waiting({ app, update, isPhone }: ViewProps) {
  const jobs = update.jobs_running;
  const when = jobs === 0 ? 'Starts in a moment.' : `Starts when ${plural(jobs, 'running job finishes', 'running jobs finish')}.`;
  return (
    <Group>
      <Status>
        <Row name={`Update to v${update.latest} is waiting`} caption={`${when} New jobs wait.`} stack={isPhone}>
          <Action isPhone={isPhone} variant="secondary" onClick={() => void app.cancelUpdate()}>Cancel update</Action>
        </Row>
      </Status>
    </Group>
  );
}

function ConfirmNow({ open, jobs, isPhone, onOpenChange, onConfirm }: {
  open: boolean; jobs: number; isPhone: boolean; onOpenChange: (open: boolean) => void; onConfirm: () => void;
}) {
  const admin = useRole() === 'admin';
  const size = isPhone ? 'large' : 'medium';
  const server = useAskedServer();
  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open={open}
      onOpenChange={onOpenChange}
      title={<ServerTitle server={server} isPhone={isPhone}>Update now</ServerTitle>}
      footer={
        <>
          <CancelButton size={size} onClick={() => onOpenChange(false)} />
          <AdminOnly allowed={admin}>
            <Button variant="error" size={size} onClick={() => { onOpenChange(false); onConfirm(); }}>Update now</Button>
          </AdminOnly>
        </>
      }
    >
      <div className="copy-14 flex flex-col gap-2 text-gray-900">
        <p className="font-medium text-gray-1000">{plural(jobs, 'running job', 'running jobs')} will be interrupted.</p>
        <p>The daemon and this dashboard restart.</p>
      </div>
    </ResponsiveDialog>
  );
}

function InstallRow({ app, update, isPhone }: ViewProps) {
  const [confirm, setConfirm] = React.useState(false);
  const [pending, setPending] = React.useState(false);
  // The status can be minutes old; the dashboard counts jobs every few seconds.
  const jobs = Math.max(update.jobs_running, app.status?.active_jobs ?? 0);
  const install = async (when: 'now' | 'idle') => {
    setPending(true);
    await app.installUpdate(when);
    setPending(false);
  };
  const name = jobs > 0 ? plural(jobs, 'job is running', 'jobs are running') : null;
  const caption = jobs === 0
    ? 'The daemon restarts. No job is running.'
    : `Update now interrupts ${jobs === 1 ? 'it' : 'them'}.`;
  return (
    <div>
      <Row name={name} caption={caption} stack={isPhone}>
        <div className={isPhone ? 'flex flex-col gap-3' : 'flex gap-2'}>
          <Action isPhone={isPhone} variant={jobs > 0 ? 'secondary' : 'primary'} disabled={pending}
            onClick={() => (jobs > 0 ? setConfirm(true) : void install('idle'))}>
            Update now
          </Action>
          {jobs > 0 && (
            <Action isPhone={isPhone} disabled={pending} onClick={() => void install('idle')}>Update when jobs finish</Action>
          )}
        </div>
      </Row>
      {jobs > 0 && (
        <p className={cn('copy-13 pb-3 text-gray-900', !isPhone && 'text-right')}>Update when jobs finish: new jobs wait until then.</p>
      )}
      <ConfirmNow open={confirm} jobs={jobs} isPhone={isPhone} onOpenChange={setConfirm} onConfirm={() => void install('now')} />
    </div>
  );
}

function WhatsNew({ url }: { url: string }) {
  if (!url.startsWith('https://github.com/')) return null;
  return (
    <a href={url} target="_blank" rel="noreferrer"
      className="label-14 hit-44 inline-flex items-center gap-1 font-medium text-blue-900 hover:underline">
      What&apos;s new
      <ExternalLink className="h-4 w-4" strokeWidth={1.5} aria-hidden="true" />
    </a>
  );
}

function Available({ app, update, isPhone }: ViewProps) {
  const server = useAskedServer();
  return (
    <div>
      <Group>
        <Status>
          <Row name={`actr v${update.latest} is available`}
            caption={`${server || 'This computer'} runs v${update.current}. Updating restarts the daemon.`}>
            <WhatsNew url={update.release_url} />
          </Row>
        </Status>
        {!update.blocked && <InstallRow app={app} update={update} isPhone={isPhone} />}
      </Group>
    </div>
  );
}

function Failed({ app, update, isPhone }: ViewProps) {
  return (
    <Group>
      <Status>
        <Row name="The update failed" caption={update.error} stack={isPhone}>
          {/* 'idle' never interrupts a job and starts at once when none runs. */}
          <Action isPhone={isPhone} onClick={() => void app.installUpdate('idle')}>Try again</Action>
        </Row>
      </Status>
    </Group>
  );
}

function UpToDate({ app, update, isPhone }: ViewProps) {
  const [check, setCheck] = React.useState<'' | 'pending' | 'failed'>('');
  const run = async () => {
    setCheck('pending');
    setCheck((await app.checkUpdate()) ? '' : 'failed');
  };
  const checked = update.checked_at ? `Checked ${formatRelativeTime(update.checked_at)}.` : 'Not checked yet.';
  return (
    <Group>
      <Status>
        <Row name={update.checked_at ? `actr v${update.current} is up to date` : `actr v${update.current}`}
          caption={check === 'failed' ? 'Could not look for a new version.' : checked} stack={isPhone}>
          {!update.blocked && (
            <Action isPhone={isPhone} variant="secondary" pending={check === 'pending'} pendingLabel="Checking…" onClick={() => void run()}>
              Check now
            </Action>
          )}
        </Row>
      </Status>
    </Group>
  );
}

function releaseView(props: ViewProps, running: boolean) {
  if (running) return <Updating update={props.update} lost={props.app.updateAway === 'lost'} />;
  if (props.update.state === 'waiting') return <Waiting {...props} />;
  if (props.update.state === 'failed') return <Failed {...props} />;
  return props.update.available ? <Available {...props} /> : <UpToDate {...props} />;
}

export function ReleaseRows({ running, ...props }: ViewProps & { running: boolean }) {
  return (
    <div>
      {releaseView(props, running)}
      {props.update.restart_by_hand && (
        <p className="copy-13 pt-2 text-gray-900">The daemon runs in a terminal and still has the old version. Restart it there.</p>
      )}
    </div>
  );
}

export function BlockedRows({ update, isPhone }: { update: UpdateStatus; isPhone: boolean }) {
  if (update.blocked === 'development') {
    return <Group><Row name="This is a development build." caption="It does not update itself." /></Group>;
  }
  return (
    <div className="flex flex-col gap-2">
      <p className="copy-14 text-gray-1000">Update it by hand on that computer.</p>
      <CommandBox command={update.command} size={isPhone ? 'default' : 'small'} className="w-full" />
    </div>
  );
}

const POLICIES: [UpdatePolicy, string][] = [
  ['ask', 'Ask me first'],
  ['idle', 'When no jobs run'],
  ['nightly', 'Every night at 03:00'],
];

export function AutomaticUpdates({ update, isPhone, disabled, onChange }: {
  update: UpdateStatus; isPhone: boolean; disabled: boolean; onChange: (policy: UpdatePolicy) => Promise<void>;
}) {
  const admin = useRole() === 'admin';
  return (
    <Group title="Automatic updates">
      <Row name="Install updates" caption="Looks for a new version once a day while this dashboard runs." stack={isPhone}>
        <div className={isPhone ? 'w-full' : 'w-[200px]'}>
          <AdminOnly allowed={admin}>
            <Select aria-label="Install updates" sizeVariant={isPhone ? 'large' : 'small'} value={update.policy} disabled={disabled}
              onChange={(e) => void onChange(e.target.value as UpdatePolicy)}>
              {POLICIES.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </Select>
          </AdminOnly>
        </div>
      </Row>
    </Group>
  );
}
