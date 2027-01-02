import * as React from 'react';
import { TriangleAlert } from 'lucide-react';
import { createSecret, secretExists } from '@/lib/api';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Input } from '@/components/ui/input';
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
      <p className="mt-1 flex items-center gap-1.5 text-[12px] leading-[16px] text-actr-warn">
        <TriangleAlert className="h-3.5 w-3.5 flex-shrink-0" aria-hidden="true" />
        <span>This name exists. Saving replaces its value.</span>
      </p>
    );
  }
  return (
    <p className="mt-1 text-[12px] leading-[16px] text-actr-muted-text">
      No spaces and no equals sign.
    </p>
  );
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

  React.useEffect(() => {
    if (!open) return;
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
  const valueError = submitAttempted && secretValue.length === 0 ? 'Secret value is required.' : null;
  const isDuplicate = !keyError && trimmedKey.length > 0 && (existingKeys.has(trimmedKey) || trimmedKey === discoveredKey);

  return {
    keyName, setKeyName, secretValue, setSecretValue, masked, setMasked,
    setKeyTouched, submitAttempted, setSubmitAttempted,
    submitting, setSubmitting, submitError, setSubmitError,
    trimmedKey, keyError, valueError, isDuplicate, setDiscoveredKey,
  };
}

type AddSecretState = ReturnType<typeof useAddSecretState>;

function AddSecretFields({
  form,
  isPhone,
  keyInputRef,
}: {
  form: AddSecretState;
  isPhone: boolean;
  keyInputRef: React.RefObject<HTMLInputElement | null>;
}) {
  return (
    <>
      <div>
        <label htmlFor="secret-key-input" className="mb-1.5 block text-[12px] leading-[16px] font-medium text-actr-fg">
          Key name <span className="text-actr-err">*</span>
        </label>
        <Input
          ref={keyInputRef}
          id="secret-key-input"
          type="text"
          sizeVariant={isPhone ? 'phone' : 'default'}
          value={form.keyName}
          readOnly={form.submitting}
          onChange={(e) => form.setKeyName(e.target.value)}
          onBlur={() => { if (form.keyName.trim().length > 0 || form.submitAttempted) form.setKeyTouched(true); }}
          placeholder="NPM_TOKEN"
          error={form.keyError ?? undefined}
          className="font-mono"
        />
        <KeyFieldFooter keyError={form.keyError} isDuplicate={form.isDuplicate} />
      </div>
      <div>
        <label htmlFor="secret-value-input" className="mb-1.5 block text-[12px] leading-[16px] font-medium text-actr-fg">
          Secret value <span className="text-actr-err">*</span>
        </label>
        <Textarea
          id="secret-value-input"
          rows={3}
          secretToggle
          masked={form.masked}
          onMaskedChange={form.setMasked}
          value={form.secretValue}
          readOnly={form.submitting}
          onChange={(e) => form.setSecretValue(e.target.value)}
          placeholder="Paste the value"
          error={form.valueError ?? undefined}
          className="font-mono"
        />
      </div>
    </>
  );
}

function AddSecretActions({
  form,
  isPhone,
  onCancel,
}: {
  form: AddSecretState;
  isPhone: boolean;
  onCancel: () => void;
}) {
  const size = isPhone ? 'phone' : 'default';
  return (
    <DialogFooter>
      <Button type="button" variant="outline" size={size} disabled={form.submitting} onClick={onCancel}>
        Cancel
      </Button>
      <Button
        type="submit"
        variant="primary"
        size={size}
        pending={form.submitting}
        pendingLabel={form.isDuplicate ? 'Replacing…' : 'Saving…'}
      >
        {form.isDuplicate ? 'Replace secret' : 'Save secret'}
      </Button>
    </DialogFooter>
  );
}

export function AddSecretDialog({ open, existingKeys, isPhone, onOpenChange, onSaved }: AddSecretDialogProps) {
  const keyInputRef = React.useRef<HTMLInputElement | null>(null);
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
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        onOpenAutoFocus={(e) => { e.preventDefault(); keyInputRef.current?.focus(); }}
        onEscapeKeyDown={(e) => { if (form.submitting) e.preventDefault(); }}
        onPointerDownOutside={(e) => { if (form.submitting) e.preventDefault(); }}
      >
        <DialogHeader>
          <DialogTitle>{form.isDuplicate ? 'Replace secret' : 'Add secret'}</DialogTitle>
        </DialogHeader>
        <form onSubmit={(e) => void handleSubmit(e)} noValidate className="space-y-4">
          <AddSecretFields form={form} isPhone={isPhone} keyInputRef={keyInputRef} />
          {form.submitError && (
            <p role="alert" className="text-[12px] leading-[16px] text-actr-err">{form.submitError}</p>
          )}
          <AddSecretActions form={form} isPhone={isPhone} onCancel={() => handleOpenChange(false)} />
        </form>
      </DialogContent>
    </Dialog>
  );
}
