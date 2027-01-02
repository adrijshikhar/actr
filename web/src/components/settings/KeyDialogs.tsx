import * as React from 'react';
import { Copy, TriangleAlert } from 'lucide-react';
import { Check } from '@/components/animate-ui/icons/check';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { NameInTitle } from '@/components/ui/name-in-title';
import { Note } from '@/components/ui/note';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { Select } from '@/components/ui/select';
import { useAppContext } from '@/context/AppContext';
import { ApiError, isNetworkError } from '@/lib/api';
import { copyText } from '@/lib/copy';
import { createKey, rotateKey, revokeKey, updateServer, type Role, type ServerKey } from '@/lib/servers-api';
import { logIn } from '@/lib/session';
import { cn } from '@/lib/utils';

export const ROLE_LABEL: Record<Role, string> = { admin: 'Admin', observer: 'Observer' };

const noAnswer = (err: unknown) => isNetworkError(err) || (err instanceof ApiError && err.code === 'no_answer');

const failureText = (err: unknown) => {
  if (noAnswer(err)) return 'No answer. Check the list before you try again.';
  return err instanceof Error ? err.message : 'Request failed';
};

/** One request at a time, also for a second click or Enter in the same frame. */
function useOnce() {
  const busy = React.useRef(false);
  const [pending, setPending] = React.useState(false);
  const run = async (request: () => Promise<void>) => {
    if (busy.current) return;
    busy.current = true;
    setPending(true);
    try {
      await request();
    } finally {
      busy.current = false;
      setPending(false);
    }
  };
  return { pending, run };
}

const ROLES: { value: Role; text: string }[] = [
  { value: 'observer', text: 'May look, not change. Cannot see secrets or access keys.' },
  { value: 'admin', text: 'May do everything, also change secrets and stop the daemon.' },
];

const EXPIRES = [['', 'Never'], ['30', 'In 30 days'], ['90', 'In 90 days'], ['365', 'In 1 year']];

const NAME_ERRORS: Record<string, string> = {
  name_taken: 'You already have a key with this name.',
  bad_name: 'Use lowercase letters, digits and hyphens.',
};

const LABEL = 'label-13 mb-2 block text-gray-900';
const FORM_ID = 'new-key-form';

/** Mounted only while open, so it starts empty each time. */
export function NewKeyDialog({ onClose, onChanged }: { onClose: () => void; onChanged: () => void }) {
  const { isPhone, holdAuthErrors, setShownKey, keyLock } = useAppContext();
  const [name, setName] = React.useState('');
  const [role, setRole] = React.useState<Role>('observer');
  const [days, setDays] = React.useState('');
  const [error, setError] = React.useState<unknown>(null);
  const { pending, run } = useOnce();
  const size = isPhone ? 'large' : 'medium';
  const nameError = error instanceof ApiError ? NAME_ERRORS[error.code ?? ''] : undefined;
  const close = () => { if (!pending) onClose(); };

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || keyLock.current) return;
    keyLock.current = true;
    void run(async () => {
      setError(null);
      holdAuthErrors(true);
      try {
        const made = await createKey({ name: name.trim(), role, ...(days && { expires_days: Number(days) }) });
        setShownKey({ name: made.name, key: made.key });
        onClose();
        onChanged();
      } catch (err) {
        keyLock.current = false;
        holdAuthErrors(false);
        setError(err);
        if (noAnswer(err)) onChanged();
      }
    });
  };

  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open
      onOpenChange={(open) => { if (!open) close(); }}
      title="New key"
      footer={
        <>
          <Button variant="secondary" size={size} disabled={pending} onClick={close}>Cancel</Button>
          <Button type="submit" form={FORM_ID} size={size} disabled={!name.trim()} pending={pending} pendingLabel="Creating…">
            Create key
          </Button>
        </>
      }
    >
      <form id={FORM_ID} onSubmit={submit} noValidate className="flex flex-col gap-4">
        <div>
          <label htmlFor="key-name" className={LABEL}>Name *</label>
          <Input
            autoFocus
            id="key-name"
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            sizeVariant={size}
            className={isPhone ? 'h-11' : undefined}
            value={name}
            readOnly={pending}
            onChange={(e) => setName(e.target.value)}
            error={nameError}
          />
        </div>
        <fieldset className="flex flex-col gap-2" disabled={pending}>
          <legend className={LABEL}>Role</legend>
          {ROLES.map((option) => (
            <label
              key={option.value}
              className={cn(
                'flex cursor-pointer items-start gap-3 rounded-md border px-[15px] py-[11px]',
                role === option.value ? 'border-gray-1000 bg-gray-200' : 'border-gray-400 bg-background-100'
              )}
            >
              <input
                type="radio"
                name="key-role"
                className="mt-0.5 h-4 w-4 shrink-0 accent-(--ds-gray-1000)"
                checked={role === option.value}
                onChange={() => setRole(option.value)}
              />
              <span className="flex flex-col gap-0.5">
                <span className="label-14 font-medium text-gray-1000">{ROLE_LABEL[option.value]}</span>
                <span className="copy-13 text-gray-900">{option.text}</span>
              </span>
            </label>
          ))}
        </fieldset>
        <div>
          <label htmlFor="key-expires" className={LABEL}>Expires</label>
          <Select id="key-expires" sizeVariant={size} className={isPhone ? 'h-11' : undefined} value={days} disabled={pending} onChange={(e) => setDays(e.target.value)}>
            {EXPIRES.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </Select>
        </div>
        {error !== null && !nameError && <Note tone="red">{failureText(error)}</Note>}
      </form>
    </ResponsiveDialog>
  );
}

export interface KeyQuestion {
  action: 'rotate' | 'revoke';
  key: ServerKey;
}

const QUESTIONS = {
  rotate: { verb: 'Rotate', pending: 'Rotating…', text: 'The old key stops at once. Everything that uses it needs the new one.' },
  revoke: { verb: 'Revoke', pending: 'Revoking…', text: 'It stops working at once. This cannot be undone.' },
} as const;

/** Rotate or revoke, asked. Mounted only while open. */
export function KeyQuestionDialog({ question, onClose, onChanged }: { question: KeyQuestion; onClose: () => void; onChanged: () => void }) {
  const { isPhone, holdAuthErrors, setShownKey, keyLock, servers } = useAppContext();
  const [error, setError] = React.useState<unknown>(null);
  const { pending, run } = useOnce();
  const { action, key: { name } } = question;
  const { verb, text, pending: pendingLabel } = QUESTIONS[action];
  const size = isPhone ? 'large' : 'medium';
  const close = () => { if (!pending) onClose(); };

  // The key in use stops at once: hold the 401s before asking, until Done.
  const rotate = async () => {
    const { chosen } = servers;
    // The address the page shows now: the new key must not follow a later change of it.
    const address = servers.saved.find((s) => s.name === chosen)?.address;
    const { key, current = false } = await rotateKey(name);
    setShownKey({ name, key, saving: current });
    onClose();
    if (!current) return onChanged();
    let saveError: string | undefined;
    try {
      if (!chosen) await logIn(key);
      else if (address) await updateServer(chosen, { address, key });
      else throw new Error('the server is not in the loaded list');
    } catch {
      saveError = chosen
        ? 'The new key could not be saved. Copy it, then edit the server in Settings > Servers.'
        : 'This browser could not log in with the new key. Copy it, then log in with it.';
    }
    setShownKey((shown) => shown && { ...shown, saving: false, saveError });
    onChanged();
  };

  const confirm = () => void run(async () => {
    setError(null);
    try {
      if (action === 'rotate') {
        if (keyLock.current) return;
        keyLock.current = true;
        holdAuthErrors(true);
        await rotate();
      } else {
        await revokeKey(name);
        onClose();
        onChanged();
      }
    } catch (err) {
      if (action === 'rotate') keyLock.current = false;
      holdAuthErrors(false);
      setError(err);
      if (noAnswer(err)) onChanged();
    }
  });

  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open
      onOpenChange={(open) => { if (!open) close(); }}
      title={
        <span className="whitespace-normal">
          {verb} <NameInTitle sheet={isPhone}>{name}</NameInTitle>
          {servers.others && <> on <NameInTitle sheet={isPhone}>{servers.label}</NameInTitle></>}?
        </span>
      }
      footer={
        <>
          <Button autoFocus variant="secondary" size={size} disabled={pending} onClick={close}>Cancel</Button>
          <Button variant={action === 'revoke' ? 'error' : 'primary'} size={size} pending={pending} pendingLabel={pendingLabel} onClick={confirm}>
            {verb}
          </Button>
        </>
      }
    >
      <p className={cn('text-gray-900', isPhone ? 'copy-16' : 'copy-14')}>{text}</p>
      {error !== null && <Note tone="red">{failureText(error)}</Note>}
    </ResponsiveDialog>
  );
}

// The first control, so the dialog puts the focus on Copy by itself.
function ShownKeyBody({ value, saveError, isPhone }: { value: string; saveError?: string; isPhone: boolean }) {
  const [copied, setCopied] = React.useState<boolean | null>(null);
  return (
    <div className="flex flex-col gap-2">
      {/* On the phone Copy stands under the key, so that the key gets the whole width. */}
      <div className={cn('flex gap-3 rounded-md border bg-background-100 py-[11px] pl-[15px]', isPhone ? 'flex-col pr-[15px]' : 'items-center pr-[11px]')}>
        <code className="copy-13-mono min-w-0 flex-1 select-all break-all text-gray-1000">{value}</code>
        <Button variant="secondary" size={isPhone ? 'large' : 'small'} className={isPhone ? 'w-full' : 'shrink-0'} onClick={() => void copyText(value).then(setCopied)}>
          {copied ? <Check size={16} strokeWidth={1.5} aria-hidden="true" /> : <Copy className="h-4 w-4" strokeWidth={1.5} aria-hidden="true" />}
          Copy
        </Button>
      </div>
      {copied === false && <p role="status" className="label-13 text-red-900">Could not copy. Select the key and copy it.</p>}
      <p className="label-13 flex items-center gap-2 text-amber-900">
        <TriangleAlert className="h-4 w-4 shrink-0" aria-hidden="true" />
        <span>You cannot see it again. Save it now.</span>
      </p>
      {saveError && <Note tone="red">{saveError}</Note>}
    </div>
  );
}

/**
 * A new key, shown one time. It sits beside the page, not in Settings, so that nothing but Done
 * takes it away: not a closed Settings, a changed layout or a changed section.
 */
export function ShownKeyDialog() {
  const { isPhone, shownKey, setShownKey, holdAuthErrors, keyLock } = useAppContext();
  if (!shownKey) return null;
  const done = () => {
    setShownKey(null);
    keyLock.current = false;
    holdAuthErrors(false);
  };
  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open
      locked
      onOpenChange={() => {}}
      title={<span className="whitespace-normal">Key for <NameInTitle sheet={isPhone}>{shownKey.name}</NameInTitle></span>}
      footer={<Button size={isPhone ? 'large' : 'medium'} disabled={shownKey.saving} onClick={done}>Done</Button>}
    >
      <ShownKeyBody value={shownKey.key} saveError={shownKey.saveError} isPhone={isPhone} />
    </ResponsiveDialog>
  );
}
