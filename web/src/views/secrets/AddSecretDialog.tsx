import * as React from 'react';
import { TriangleAlert } from 'lucide-react';
import { createSecret, secretExists } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Note } from '@/components/ui/note';
import { ResponsiveDialog } from '@/components/ui/responsive-dialog';
import { Textarea } from '@/components/ui/textarea';
import { extractErrorMessage, validateSecretKey } from './helpers';

export interface AddSecretDialogProps {
  open: boolean;
  existingKeys: Set<string>;
  isPhone: boolean;
  onOpenChange: (open: boolean) => void;
  onSaved: (key: string, replaced: boolean) => Promise<void> | void;
}

function KeyFieldFooter({ keyError, isDuplicate }: { keyError: string | null; isDuplicate: boolean }) {
  if (keyError) return null;
  if (isDuplicate) {
    return (
      <p className="label-13 mt-2 flex items-center gap-2 text-amber-900">
        <TriangleAlert className="h-4 w-4 shrink-0" aria-hidden="true" />
        <span>This name exists. Saving replaces its value.</span>
      </p>
    );
  }
  return <p className="label-13 mt-2 text-gray-900">No spaces and no equals sign.</p>;
}

function useAddSecretState(open: boolean, existingKeys: Set<string>) {
  const [keyName, setKeyName] = React.useState('');
  const [secretValue, setSecretValue] = React.useState('');
  const [masked, setMasked] = React.useState(true);
  const [keyTouched, setKeyTouched] = React.useState(false);
  const [submitAttempted, setSubmitAttempted] = React.useState(false);
  const [submitting, setSubmitting] = React.useState(false);
  const [submitError, setSubmitError] = React.useState<string | null>(null);
  const [discoveredKey, setDiscoveredKey] = React.useState<string | null>(null);

  // Also on close, so that the value does not stay in memory.
  React.useEffect(() => {
    setKeyName('');
    setSecretValue('');
    setMasked(true);
    setKeyTouched(false);
    setSubmitAttempted(false);
    setSubmitError(null);
    setDiscoveredKey(null);
  }, [open]);

  const trimmedKey = keyName.trim();
  const keyError = keyTouched || submitAttempted ? validateSecretKey(keyName, submitAttempted) : null;
  const isDuplicate = !keyError && trimmedKey.length > 0 && (existingKeys.has(trimmedKey) || trimmedKey === discoveredKey);

  return {
    keyName, setKeyName, secretValue, setSecretValue, masked, setMasked,
    setKeyTouched, submitAttempted, setSubmitAttempted,
    submitting, setSubmitting, submitError, setSubmitError,
    trimmedKey, keyError, isDuplicate, setDiscoveredKey,
  };
}

type AddSecretState = ReturnType<typeof useAddSecretState>;

const LABEL = 'label-13 mb-2 block text-gray-900';

function AddSecretFields({ form, isPhone }: { form: AddSecretState; isPhone: boolean }) {
  const size = isPhone ? 'large' : 'medium';
  return (
    <div className="flex flex-col gap-4">
      <div>
        <label htmlFor="secret-key-input" className={LABEL}>Key name *</label>
        <Input
          autoFocus
          id="secret-key-input"
          type="text"
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          sizeVariant={size}
          value={form.keyName}
          readOnly={form.submitting}
          onChange={(e) => form.setKeyName(e.target.value)}
          onBlur={() => { if (form.keyName.trim().length > 0 || form.submitAttempted) form.setKeyTouched(true); }}
          placeholder={isPhone ? 'For example API_KEY' : 'NPM_TOKEN'}
          error={form.keyError ?? undefined}
          className="font-mono"
        />
        <KeyFieldFooter keyError={form.keyError} isDuplicate={form.isDuplicate} />
      </div>
      <div>
        <label htmlFor="secret-value-input" className={LABEL}>Secret value *</label>
        <Textarea
          id="secret-value-input"
          rows={3}
          autoComplete="off"
          spellCheck={false}
          sizeVariant={size}
          secretToggle
          masked={form.masked}
          onMaskedChange={form.setMasked}
          value={form.secretValue}
          readOnly={form.submitting}
          onChange={(e) => form.setSecretValue(e.target.value)}
          placeholder="Paste the value"
          className="block font-mono"
        />
      </div>
    </div>
  );
}

const FORM_ID = 'add-secret-form';

function AddSecretActions({ form, isPhone, onCancel }: { form: AddSecretState; isPhone: boolean; onCancel: () => void }) {
  const size = isPhone ? 'large' : 'medium';
  return (
    <>
      <Button variant="secondary" size={size} disabled={form.submitting} onClick={onCancel}>
        Cancel
      </Button>
      <Button
        type="submit"
        form={FORM_ID}
        size={size}
        disabled={!form.trimmedKey || !form.secretValue}
        pending={form.submitting}
        pendingLabel={form.isDuplicate ? 'Replacing…' : 'Saving…'}
      >
        {form.isDuplicate ? 'Replace secret' : 'Save secret'}
      </Button>
    </>
  );
}

export function AddSecretDialog({ open, existingKeys, isPhone, onOpenChange, onSaved }: AddSecretDialogProps) {
  const form = useAddSecretState(open, existingKeys);

  const handleOpenChange = (next: boolean) => {
    if (!next && form.submitting) return;
    onOpenChange(next);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (form.submitting) return;
    form.setSubmitAttempted(true);
    form.setKeyTouched(true);
    form.setSubmitError(null);
    if (validateSecretKey(form.keyName, true) || form.secretValue.length === 0) return;

    try {
      form.setSubmitting(true);
      const replaced = await secretExists(form.trimmedKey);
      if (replaced && !form.isDuplicate) {
        form.setDiscoveredKey(form.trimmedKey);
        return;
      }
      await createSecret(form.trimmedKey, form.secretValue, 'global');
      await onSaved(form.trimmedKey, replaced);
      onOpenChange(false);
    } catch (err) {
      form.setSubmitError(extractErrorMessage(err, 'Failed to save secret.'));
    } finally {
      form.setSubmitting(false);
    }
  };

  return (
    <ResponsiveDialog
      isPhone={isPhone}
      open={open}
      onOpenChange={handleOpenChange}
      title={form.isDuplicate ? 'Replace secret' : 'Add secret'}
      footer={<AddSecretActions form={form} isPhone={isPhone} onCancel={() => handleOpenChange(false)} />}
    >
      <form id={FORM_ID} onSubmit={(e) => void handleSubmit(e)} noValidate className="flex flex-col gap-4">
        <AddSecretFields form={form} isPhone={isPhone} />
        {form.submitError && <Note tone="red">{form.submitError}</Note>}
      </form>
    </ResponsiveDialog>
  );
}
