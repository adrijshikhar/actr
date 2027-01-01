import * as React from 'react';
import { Plus } from 'lucide-react';
import { fetchSecrets, isUnauthorizedError, type SecretMetadata } from '@/lib/api';
import { Banner } from '@/components/ui/banner';
import { Button } from '@/components/ui/button';
import { AddSecretDialog } from './secrets/AddSecretDialog';
import { DeleteSecretDialog } from './secrets/DeleteSecretDialog';
import { SecretsTable } from './secrets/SecretsTable';
import { extractErrorMessage, useOptionalAppContext } from './secrets/helpers';

export interface SecretsViewProps {
  secrets?: SecretMetadata[];
  onRefresh?: () => void;
  isLoading?: boolean;
}

const EMPTY_SECRETS: SecretMetadata[] = [];

function useSecretsData(initialSecrets: SecretMetadata[], isUnauthorized: boolean) {
  const [secretsList, setSecretsList] = React.useState<SecretMetadata[]>(initialSecrets);
  const [errorMessage, setErrorMessage] = React.useState<string | null>(null);
  const prevInitialRef = React.useRef(initialSecrets);

  React.useEffect(() => {
    if (prevInitialRef.current !== initialSecrets) {
      prevInitialRef.current = initialSecrets;
      setSecretsList(initialSecrets);
    }
  }, [initialSecrets]);

  const loadData = React.useCallback(async () => {
    if (isUnauthorized) return;
    try {
      const data = await fetchSecrets();
      setSecretsList(data || []);
      setErrorMessage(null);
    } catch (err) {
      if (isUnauthorizedError(err)) return;
      setErrorMessage(extractErrorMessage(err, 'Failed to fetch secrets'));
    }
  }, [isUnauthorized]);

  React.useEffect(() => { void loadData(); }, [loadData]);

  return { secretsList, errorMessage, setErrorMessage, loadData };
}

function useSecretsContextSync(loadData: () => Promise<void>, anyDialogOpen: boolean) {
  const ctx = useOptionalAppContext();
  const refreshHandlerRef = ctx?.refreshHandlerRef;
  const setExternalDialogOpen = ctx?.setExternalDialogOpen;

  React.useEffect(() => {
    if (!refreshHandlerRef) return;
    refreshHandlerRef.current = loadData;
    return () => { if (refreshHandlerRef.current === loadData) refreshHandlerRef.current = null; };
  }, [refreshHandlerRef, loadData]);

  React.useEffect(() => {
    setExternalDialogOpen?.(anyDialogOpen);
  }, [setExternalDialogOpen, anyDialogOpen]);

  React.useEffect(() => () => { setExternalDialogOpen?.(false); }, [setExternalDialogOpen]);

  return ctx;
}

function SecretsHeaderRow({
  count,
  isPhone,
  addBtnRef,
  onAddClick,
}: {
  count: number;
  isPhone: boolean;
  addBtnRef: React.RefObject<HTMLButtonElement | null>;
  onAddClick: () => void;
}) {
  const countLabel = `${count} ${count === 1 ? 'secret' : 'secrets'}`;
  return (
    <div className="flex min-h-8 items-center justify-between gap-4">
      <h2 className="text-[13px] leading-[20px] font-medium text-actr-heading tabular-nums">
        {countLabel}
      </h2>
      <Button ref={addBtnRef} variant="primary" size={isPhone ? 'phone' : 'default'} onClick={onAddClick}>
        <Plus className="h-3.5 w-3.5" aria-hidden="true" />
        <span>Add secret</span>
      </Button>
    </div>
  );
}

function useSecretsController(initialSecrets: SecretMetadata[]) {
  const [isAddOpen, setIsAddOpen] = React.useState(false);
  const [deleteTargetKey, setDeleteTargetKey] = React.useState<string | null>(null);
  const addSecretBtnRef = React.useRef<HTMLButtonElement | null>(null);
  const deleteTriggerRef = React.useRef<HTMLButtonElement | null>(null);

  const ctx = useOptionalAppContext();
  const data = useSecretsData(initialSecrets, ctx?.isUnauthorized ?? false);
  useSecretsContextSync(data.loadData, isAddOpen || Boolean(deleteTargetKey));

  const existingKeys = React.useMemo(() => new Set(data.secretsList.map((s) => s.key)), [data.secretsList]);
  const openAdd = () => { data.setErrorMessage(null); setIsAddOpen(true); };
  const openDelete = (key: string, trigger: HTMLButtonElement) => {
    deleteTriggerRef.current = trigger;
    setDeleteTargetKey(key);
  };
  const notifyMutation = async (title: string) => {
    ctx?.pushToast({ id: `secret-${Date.now()}`, kind: 'success', title });
    await data.loadData();
  };
  const restoreDeleteFocus = (deleted: boolean) => {
    if (deleted) addSecretBtnRef.current?.focus();
    else if (deleteTriggerRef.current?.isConnected) deleteTriggerRef.current.focus();
  };

  return {
    ...data, isUnauthorized: ctx?.isUnauthorized ?? false, isPhone: ctx?.isPhone ?? false, isAddOpen, setIsAddOpen,
    deleteTargetKey, setDeleteTargetKey, addSecretBtnRef,
    existingKeys, openAdd, openDelete, notifyMutation, restoreDeleteFocus,
  };
}

export function SecretsView({ secrets: initialSecrets = EMPTY_SECRETS }: SecretsViewProps) {
  const s = useSecretsController(initialSecrets);

  return (
    <div className="space-y-4">
      {s.isUnauthorized ? <span>—</span> : <SecretsHeaderRow count={s.secretsList.length} isPhone={s.isPhone} addBtnRef={s.addSecretBtnRef} onAddClick={s.openAdd} />}
      {s.errorMessage && (
        <Banner kind="error" action={<Button variant="ghost" onClick={() => s.setErrorMessage(null)}>Dismiss</Button>}>
          {s.errorMessage}
        </Banner>
      )}
      {!s.isUnauthorized && <SecretsTable secrets={s.secretsList} isPhone={s.isPhone} onAddClick={s.openAdd} onDeleteClick={s.openDelete} />}
      <AddSecretDialog
        open={s.isAddOpen}
        existingKeys={s.existingKeys}
        isPhone={s.isPhone}
        onOpenChange={s.setIsAddOpen}
        onSaved={(key, replaced) => s.notifyMutation(replaced ? `Secret ${key} replaced` : `Secret ${key} saved`)}
      />
      <DeleteSecretDialog
        targetKey={s.deleteTargetKey}
        isPhone={s.isPhone}
        onClose={() => s.setDeleteTargetKey(null)}
        onDeleted={(key) => s.notifyMutation(`Secret ${key} deleted`)}
        onRestoreFocus={s.restoreDeleteFocus}
      />
    </div>
  );
}
