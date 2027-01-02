import * as React from 'react';
import { ChevronRight, KeyRound, Plus } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { CommandBox, Skeleton } from '@/components/ui/controls';
import { Drawer } from '@/components/ui/drawer';
import { EmptyState } from '@/components/ui/empty-state';
import { NameInTitle } from '@/components/ui/name-in-title';
import { ApiError } from '@/lib/api';
import { formatRelativeTime } from '@/lib/format';
import { fetchKeys, type ServerKey } from '@/lib/servers-api';
import { cn } from '@/lib/utils';
import { KeyQuestionDialog, NewKeyDialog, ROLE_LABEL, type KeyQuestion } from './KeyDialogs';

/** '2 Apr', with the year when it is not this one. */
function day(iso: string): string {
  const date = new Date(iso);
  const text = `${date.getDate()} ${date.toLocaleString('en-US', { month: 'short' })}`;
  return date.getFullYear() === new Date().getFullYear() ? text : `${text} ${date.getFullYear()}`;
}

const ago = (iso: string) =>
  formatRelativeTime(iso).replace(/^(\d+)([smhd])/, (_, n, unit) => `${n} ${unit === 'm' ? 'min' : unit}`);

const isExpired = (key: ServerKey) => Boolean(key.expires) && Date.parse(key.expires!) <= Date.now();

function Expiry({ item }: { item: ServerKey }) {
  if (!item.expires) return 'Never expires';
  if (isExpired(item)) return <span className="text-red-900">Expired {day(item.expires)}</span>;
  return `Expires ${day(item.expires)}`;
}

const used = (key: ServerKey) => (key.last_used ? `used ${ago(key.last_used)}` : 'never used');

function Caption({ item }: { item: ServerKey }) {
  return <><Expiry item={item} />, {used(item)}</>;
}

const SETTING_TEXT = 'Set in web.yaml or ACTR_WEB_TOKEN';

function ThisKey() {
  return <span className="button-12 inline-flex h-5 shrink-0 items-center whitespace-nowrap rounded-xl bg-gray-200 px-2 text-gray-1000">This key</span>;
}

type Ask = (action: KeyQuestion['action'], key: ServerKey) => void;

function DesktopRow({ item, ask }: { item: ServerKey; ask: Ask }) {
  return (
    <li aria-label={item.name} className="flex min-h-16 items-center gap-4 border-t py-1.5 first:border-t-0">
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="label-14 truncate font-medium text-gray-1000">{item.name}</span>
          {item.current && <ThisKey />}
        </div>
        {/* one element, so the sentence reads as one */}
        <div className="copy-13 truncate text-gray-900"><Caption item={item} /></div>
        {item.setting && <div className="copy-13 text-gray-900">{SETTING_TEXT}</div>}
      </div>
      <span className="label-13 w-[72px] shrink-0 text-gray-900">{ROLE_LABEL[item.role]}</span>
      <div className="flex w-[152px] shrink-0 justify-end gap-2">
        {!item.setting && (
          <>
            <Button variant="secondary" size="small" aria-label={`Rotate ${item.name}`} onClick={() => ask('rotate', item)}>Rotate</Button>
            {!item.current && (
              <Button variant="secondary" size="small" aria-label={`Revoke ${item.name}`} onClick={() => ask('revoke', item)}>Revoke</Button>
            )}
          </>
        )}
      </div>
    </li>
  );
}

function PhoneRow({ item, onOpen }: { item: ServerKey; onOpen: () => void }) {
  return (
    <li className="border-t first:border-t-0">
      <button type="button" onClick={onOpen} className="flex min-h-17 w-full cursor-pointer items-center gap-3 text-left focus-visible:-outline-offset-2">
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="flex items-center gap-2">
            <span className="label-14 truncate font-medium text-gray-1000">{item.name}</span>
            {item.current && <ThisKey />}
          </span>
          <span className="label-13 truncate text-gray-900"><Caption item={item} /></span>
        </span>
        <span className="label-13 shrink-0 text-gray-900">{ROLE_LABEL[item.role]}</span>
        <ChevronRight className="h-4 w-4 shrink-0 text-gray-900" strokeWidth={1.5} aria-hidden="true" />
      </button>
    </li>
  );
}

function KeySheet({ item, onClose, ask }: { item: ServerKey; onClose: () => void; ask: Ask }) {
  const facts: [string, React.ReactNode][] = [
    ['Role', ROLE_LABEL[item.role]],
    [isExpired(item) ? 'Expired' : 'Expires', item.expires ? day(item.expires) : 'Never'],
    ['Last used', item.last_used ? ago(item.last_used) : 'Never'],
  ];
  return (
    <Drawer
      open
      onOpenChange={(open) => { if (!open) onClose(); }}
      title={<span className="whitespace-normal"><NameInTitle sheet>{item.name}</NameInTitle></span>}
      footer={item.setting ? undefined : (
        <>
          <Button variant="secondary" size="large" onClick={() => ask('rotate', item)}>Rotate</Button>
          {!item.current && <Button variant="error" size="large" onClick={() => ask('revoke', item)}>Revoke</Button>}
        </>
      )}
    >
      <dl>
        {facts.map(([name, value]) => (
          <div key={name} className="flex h-11 items-center justify-between border-t first:border-t-0">
            <dt className="label-14 text-gray-900">{name}</dt>
            <dd className={cn('label-14', name === 'Expired' ? 'text-red-900' : 'text-gray-1000')}>{value}</dd>
          </div>
        ))}
      </dl>
      {item.setting && <p className="copy-14 text-gray-900">{SETTING_TEXT}</p>}
    </Drawer>
  );
}

function useKeys() {
  const [keys, setKeys] = React.useState<ServerKey[] | null>(null);
  const [error, setError] = React.useState<unknown>(null);
  const newest = React.useRef(0);
  // A failure keeps the list that is already there.
  const load = React.useCallback(async () => {
    const asked = ++newest.current;
    try {
      const next = await fetchKeys();
      if (asked !== newest.current) return;
      setKeys(next);
      setError(null);
    } catch (err) {
      if (asked === newest.current) setError(err);
    }
  }, []);
  React.useEffect(() => { void load(); }, [load]);
  return { keys, error, load };
}

function Unavailable({ error, isPhone, onRetry }: { error: unknown; isPhone: boolean; onRetry: () => void }) {
  if (error instanceof ApiError && error.code === 'login_local') {
    return (
      <div className="flex flex-col items-start gap-3">
        <p role="status" className="copy-14 text-gray-900">Run actr web to log in</p>
        <CommandBox command="actr web" />
      </div>
    );
  }
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <p role="status" className="copy-14 text-gray-900">
        {error instanceof ApiError && error.code === 'too_old' ? error.message : 'Not available right now.'}
      </p>
      <Button variant="secondary" size={isPhone ? 'large' : 'small'} className={isPhone ? 'w-full' : undefined} onClick={onRetry}>
        Try again
      </Button>
    </div>
  );
}

export function SettingsKeysSection({ isPhone }: { isPhone: boolean }) {
  const { keys, error, load } = useKeys();
  const [adding, setAdding] = React.useState(false);
  const [question, setQuestion] = React.useState<KeyQuestion | null>(null);
  const [opened, setOpened] = React.useState<ServerKey | null>(null);

  if (!keys || (error instanceof ApiError && error.code === 'login_local')) {
    return error ? <Unavailable error={error} isPhone={isPhone} onRetry={() => void load()} /> : <Skeleton className="h-16 shrink-0" />;
  }

  const ask: Ask = (action, key) => {
    setOpened(null);
    setQuestion({ action, key });
  };
  const newKey = (
    <Button size={isPhone ? 'large' : 'small'} className={isPhone ? 'w-full shrink-0' : undefined} onClick={() => setAdding(true)}>
      <Plus className="h-4 w-4" strokeWidth={1.5} aria-hidden="true" />
      New key
    </Button>
  );
  const count = `${keys.length} ${keys.length === 1 ? 'key' : 'keys'}`;

  return (
    <div className="flex flex-col gap-3">
      {keys.length === 0 ? (
        <EmptyState
          icon={<KeyRound />}
          title="No keys yet"
          description="A key lets another computer or an agent use this actr."
          action={newKey}
        />
      ) : (
        <>
          {/* The phone shows no count, so it takes no row either. */}
          {isPhone ? <h4 className="sr-only">{count}</h4> : (
            <div className="flex min-h-8 items-center justify-between gap-4">
              <h4 className="heading-14 text-gray-1000">{count}</h4>
              {newKey}
            </div>
          )}
          <ul aria-label="Access keys">
            {keys.map((item) => isPhone
              ? <PhoneRow key={item.name} item={item} onOpen={() => setOpened(item)} />
              : <DesktopRow key={item.name} item={item} ask={ask} />)}
          </ul>
          {isPhone && newKey}
        </>
      )}
      {isPhone && opened && <KeySheet item={opened} onClose={() => setOpened(null)} ask={ask} />}
      {adding && <NewKeyDialog onClose={() => setAdding(false)} onChanged={() => void load()} />}
      {question && <KeyQuestionDialog question={question} onClose={() => setQuestion(null)} onChanged={() => void load()} />}
    </div>
  );
}
