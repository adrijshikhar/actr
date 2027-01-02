import * as React from 'react';
import { TriangleAlert } from 'lucide-react';
import { CancelButton } from '@/components/dialogs/CancelButton';
import { Button } from '@/components/ui/button';
import { Input, type InputProps } from '@/components/ui/input';
import { NameInTitle } from '@/components/ui/name-in-title';
import { Note } from '@/components/ui/note';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { SecretEyeButton } from '@/components/ui/textarea';
import { ApiError, NetworkError } from '@/lib/api';
import { chosenServer, serverHref } from '@/lib/server';
import { addServer, removeServer, updateServer, type ChangedServer, type SavedServer } from '@/lib/servers-api';
import { useOptionalAppContext } from './useOptionalAppContext';

interface Errors {
  address?: string;
  key?: string;
  name?: string;
  other?: string;
}

const NO_ACTR = 'There is no actr at this address.';

function errorsOf(err: unknown): Errors {
  if (err instanceof NetworkError) return { other: 'No answer. Is the server switched on?' };
  const code = err instanceof ApiError ? err.code : undefined;
  if (code === 'no_answer') return { address: 'No answer from this address. Is the server switched on?' };
  if (code === 'not_actr' || code === 'bad_address') return { address: NO_ACTR };
  if (code === 'too_old') return { address: 'Needs a newer actr on that server.' };
  if (code === 'wrong_key') return { key: 'This key does not belong to that server.' };
  if (code === 'name_taken') return { name: 'You already have a server with this name.' };
  if (code === 'bad_name') return { name: 'Use lowercase letters, digits and hyphens.' };
  return { other: err instanceof Error ? err.message : 'That did not work.' };
}

/** One request at a time. After a success that leaves the page, `pending` stays on. */
function useRequest() {
  const [pending, setPending] = React.useState(false);
  const [errors, setErrors] = React.useState<Errors>({});
  const busy = React.useRef(false);
  const run = async (request: () => Promise<'leaving' | void>) => {
    if (busy.current) return;
    busy.current = true;
    setPending(true);
    setErrors({});
    try {
      if ((await request()) === 'leaving') return;
    } catch (err) {
      setErrors(errorsOf(err));
    }
    busy.current = false;
    setPending(false);
  };
  const reset = React.useCallback(() => {
    busy.current = false;
    setPending(false);
    setErrors({});
  }, []);
  return { pending, errors, setErrors, run, reset };
}

function Field({ label, help, isPhone, id, ...props }: InputProps & { label: string; help?: React.ReactNode; isPhone: boolean }) {
  const fallbackId = React.useId();
  const fieldId = id ?? fallbackId;
  const helpId = `${fieldId}-help`;
  const showHelp = help && !props.error;
  return (
    <div>
      <label htmlFor={fieldId} className="label-13 mb-2 block text-gray-900">{label}</label>
      <Input
        id={fieldId}
        autoComplete="off"
        autoCapitalize="off"
        spellCheck={false}
        sizeVariant={isPhone ? 'large' : 'medium'}
        {...props}
        {...(showHelp ? { 'aria-describedby': helpId } : {})}
      />
      {showHelp && <div id={helpId} className="label-13 mt-2 text-gray-900">{help}</div>}
    </div>
  );
}

function Unencrypted() {
  return (
    <span className="flex gap-2 text-amber-900">
      <TriangleAlert className="h-4 w-4 shrink-0" aria-hidden="true" />
      <span>This address is not encrypted. Use it only in a network you trust.</span>
    </span>
  );
}

const plain = (address: string) => address.trim() !== '' && !/^https:\/\//i.test(address.trim());

const LostKey = ({ where }: { where: string }) => (
  <>Lost it? Run <code className="label-13-mono">actr keys list</code>, then <code className="label-13-mono">actr keys rotate &lt;name&gt;</code> {where}</>
);

function KeyField({ help, error, isPhone, ...props }: InputProps & { label: string; help: React.ReactNode; isPhone: boolean }) {
  const [masked, setMasked] = React.useState(true);
  return (
    <div>
      <Field
        {...props}
        isPhone={isPhone}
        help={help}
        error={error}
        type={masked ? 'password' : 'text'}
        className="pr-12 md:pr-9"
        trailingElement={
          <SecretEyeButton what="access key" isMasked={masked} onClick={() => setMasked(!masked)} className="static h-11 w-11 md:h-7 md:w-7" />
        }
      />
      {error && <p className="label-13 mt-1 text-gray-900"><LostKey where="on that computer." /></p>}
    </div>
  );
}

function Actions({ form, label, pendingLabel, disabled, pending, isPhone, onCancel }: {
  form: string; label: string; pendingLabel: string; disabled: boolean; pending: boolean; isPhone: boolean; onCancel: () => void;
}) {
  const size = isPhone ? 'large' : 'medium';
  return (
    <>
      <Button variant="secondary" size={size} disabled={pending} onClick={onCancel}>Cancel</Button>
      <Button type="submit" form={form} size={size} disabled={disabled} pending={pending} pendingLabel={pendingLabel}>{label}</Button>
    </>
  );
}

/** Counts the openings, so that each one mounts a fresh form while the dialog can still fade out. */
function useOpening(open: boolean): number {
  const [last, setLast] = React.useState({ open, count: 0 });
  if (last.open !== open) setLast({ open, count: open ? last.count + 1 : last.count });
  return last.count;
}

interface AddServerDialogProps {
  open: boolean;
  isPhone: boolean;
  onOpenChange: (open: boolean) => void;
}

export function AddServerDialog(props: AddServerDialogProps) {
  return <AddServerForm key={useOpening(props.open)} {...props} />;
}

function AddServerForm({ open, isPhone, onOpenChange }: AddServerDialogProps) {
  const [address, setAddress] = React.useState('');
  const [key, setKey] = React.useState('');
  const [name, setName] = React.useState('');
  const [askName, setAskName] = React.useState(false);
  const { pending, errors, setErrors, run } = useRequest();

  const incomplete = !address.trim() || !key.trim() || (askName && !name.trim());
  // The key is dropped here, so that it does not stay in memory.
  const close = () => {
    if (pending) return;
    setKey('');
    onOpenChange(false);
  };
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (incomplete) return;
    void run(async () => {
      try {
        const added = await addServer({ address: address.trim(), key: key.trim(), ...(askName ? { name: name.trim() } : {}) });
        try {
          sessionStorage.setItem('actr.added', added.name);
        } catch {
          // A browser without storage only misses the toast.
        }
        window.location.assign(serverHref(added.name));
        return 'leaving';
      } catch (err) {
        if (errorsOf(err).name) setAskName(true);
        throw err;
      }
    });
  };

  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open={open}
      onOpenChange={close}
      title="Add server"
      footer={<Actions form="add-server" label="Add server" pendingLabel="Adding…" disabled={incomplete} pending={pending} isPhone={isPhone} onCancel={close} />}
    >
      <form id="add-server" onSubmit={submit} noValidate className="flex flex-col gap-4">
        <Field
          autoFocus
          label="Address *"
          isPhone={isPhone}
          type="url"
          placeholder="http://192.168.1.20:18490"
          className="font-mono"
          value={address}
          readOnly={pending}
          onChange={(e) => { setAddress(e.target.value); setErrors({}); }}
          error={errors.address}
          help={plain(address) ? <Unencrypted /> : 'The address actr showed when you set it up on that server.'}
        />
        <KeyField
          label="Access key *"
          isPhone={isPhone}
          value={key}
          readOnly={pending}
          onChange={(e) => { setKey(e.target.value); setErrors({}); }}
          error={errors.key}
          help={<>Shown one time, when actr was set up on that server. <LostKey where="there." /></>}
        />
        {askName && (
          <Field
            autoFocus
            label="Name *"
            isPhone={isPhone}
            value={name}
            readOnly={pending}
            onChange={(e) => { setName(e.target.value); setErrors({}); }}
            error={errors.name}
          />
        )}
        {errors.other && <Note tone="red">{errors.other}</Note>}
      </form>
    </ResponsiveDialog>
  );
}

/** The name stays while the dialog fades out. */
function useLast<T>(value: T | null | undefined): T | undefined {
  const [last, setLast] = React.useState(value ?? undefined);
  if (value != null && value !== last) setLast(value);
  return value ?? last;
}

export function RemoveServerDialog({ name, isPhone, onClose, onRemoved }: {
  name: string | null;
  isPhone: boolean;
  onClose: () => void;
  onRemoved?: (name: string) => void;
}) {
  const shown = useLast(name) ?? '';
  const { pending, errors, run, reset } = useRequest();
  React.useEffect(reset, [name, reset]);
  const size = isPhone ? 'large' : 'medium';
  const close = () => { if (!pending) onClose(); };
  const remove = () => void run(async () => {
    await removeServer(shown);
    if (shown === chosenServer()) {
      window.location.assign(serverHref(''));
      return 'leaving';
    }
    onClose();
    onRemoved?.(shown);
  });

  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open={name !== null}
      onOpenChange={close}
      // The phone head cuts long titles; this one wraps.
      title={<span className="block whitespace-normal">Remove <NameInTitle sheet={isPhone}>{shown}</NameInTitle>?</span>}
      footer={
        <>
          <CancelButton size={size} disabled={pending} onClick={close} />
          <Button variant="error" size={size} pending={pending} pendingLabel="Removing…" onClick={remove}>Remove</Button>
        </>
      }
    >
      <p className="copy-14 text-gray-900">It only goes from this list. The server keeps running. To add it again you need its access key.</p>
      {(errors.other ?? errors.name) && <Note tone="red">{errors.other ?? errors.name}</Note>}
    </ResponsiveDialog>
  );
}

export interface EditServerDialogProps {
  /** The saved server to edit; null is closed. */
  name: string | null;
  isPhone: boolean;
  onClose: () => void;
  /** Saved (`next`) or removed (`null`). */
  onChanged?: (name: string, next: ChangedServer | null) => void;
  /** Defaults to the list of the app. */
  saved?: SavedServer[];
}

/** A change to the chosen server loads the page again. */
export function EditServerDialog(props: EditServerDialogProps) {
  const app = useOptionalAppContext();
  const server = useLast((props.saved ?? app?.servers?.saved)?.find((s) => s.name === props.name));
  const opening = useOpening(props.name !== null);
  return server ? <EditServerForm key={opening} server={server} {...props} /> : null;
}

/** A reload of the list keeps what was typed. */
function EditServerForm({ server, name, isPhone, onClose, onChanged }: EditServerDialogProps & { server: SavedServer }) {
  const [newName, setName] = React.useState(server.name);
  const [address, setAddress] = React.useState(server.address);
  const [key, setKey] = React.useState('');
  const [removing, setRemoving] = React.useState(false);
  const { pending, errors, setErrors, run } = useRequest();

  const moved = address.trim() !== server.address;
  const incomplete = !newName.trim() || !address.trim() || (moved && !key.trim());
  // The key is dropped here, so that it does not stay in memory.
  const done = () => {
    setKey('');
    onClose();
  };
  const close = () => { if (!pending) done(); };
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (incomplete) return;
    const changes = {
      ...(newName.trim() !== server.name ? { name: newName.trim() } : {}),
      // A new key goes with the address that is shown: the saved one may have changed meanwhile.
      ...(moved || key.trim() ? { address: address.trim() } : {}),
      ...(key.trim() ? { key: key.trim() } : {}),
    };
    if (Object.keys(changes).length === 0) return done();
    void run(async () => {
      const next = await updateServer(server.name, changes);
      if (server.name === chosenServer()) {
        window.location.assign(serverHref(next.name));
        return 'leaving';
      }
      done();
      onChanged?.(server.name, next);
    });
  };

  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open={name !== null}
      onOpenChange={close}
      title="Edit server"
      footer={<Actions form="edit-server" label="Save changes" pendingLabel="Saving…" disabled={incomplete} pending={pending} isPhone={isPhone} onCancel={close} />}
    >
      <form id="edit-server" onSubmit={submit} noValidate className="flex flex-col gap-4">
        <Field
          label="Name"
          isPhone={isPhone}
          value={newName}
          readOnly={pending}
          onChange={(e) => { setName(e.target.value); setErrors({}); }}
          error={errors.name}
        />
        <Field
          label="Address"
          isPhone={isPhone}
          type="url"
          className="font-mono"
          value={address}
          readOnly={pending}
          onChange={(e) => { setAddress(e.target.value); setErrors({}); }}
          error={errors.address}
          help={plain(address) ? <Unencrypted /> : undefined}
        />
        <KeyField
          label="Access key"
          isPhone={isPhone}
          value={key}
          readOnly={pending}
          onChange={(e) => { setKey(e.target.value); setErrors({}); }}
          error={errors.key}
          help={moved ? 'New address: enter its access key.' : 'Leave empty to keep the saved key.'}
        />
        {errors.other && <Note tone="red">{errors.other}</Note>}
      </form>
      {isPhone && (
        <Button variant="secondary" size="large" className="w-full shrink-0 text-red-900" disabled={pending} onClick={() => setRemoving(true)}>
          Remove server
        </Button>
      )}
      <RemoveServerDialog
        name={removing && name !== null ? name : null}
        isPhone={isPhone}
        onClose={() => setRemoving(false)}
        onRemoved={(removed) => { done(); onChanged?.(removed, null); }}
      />
    </ResponsiveDialog>
  );
}
