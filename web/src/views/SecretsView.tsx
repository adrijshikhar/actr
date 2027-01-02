import * as React from 'react';
import { Plus } from 'lucide-react';
import { fetchSecrets, isUnauthorizedError, type SecretMetadata } from '@/lib/api';
import { useTopBar } from '@/components/shell/TopBarSlots';
import { Button, ReloadButton } from '@/components/ui/button';
import { Card, CardHead } from '@/components/ui/card';
import { EmptyState } from '@/components/ui/empty-state';
import { Note } from '@/components/ui/note';
import { FloatingButton } from '@/components/ui/phone';
import { AddSecretDialog } from './secrets/AddSecretDialog';
import { DeleteSecretDialog } from './secrets/DeleteSecretDialog';
import { SecretsList } from './secrets/SecretsList';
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
}

function useSecretsController(initialSecrets: SecretMetadata[]) {
  const [isAddOpen, setIsAddOpen] = React.useState(false);
  const [deleteTargetKey, setDeleteTargetKey] = React.useState<string | null>(null);
  // Wraps the desktop button or the phone's floating button.
  const addWrapRef = React.useRef<HTMLSpanElement | null>(null);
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
    if (deleted) addWrapRef.current?.querySelector('button')?.focus();
    else if (deleteTriggerRef.current?.isConnected) deleteTriggerRef.current.focus();
  };

  return {
    ...data, isUnauthorized: ctx?.isUnauthorized ?? false, isPhone: ctx?.isPhone ?? false, isAddOpen, setIsAddOpen,
    deleteTargetKey, setDeleteTargetKey, addWrapRef,
    existingKeys, openAdd, openDelete, notifyMutation, restoreDeleteFocus,
  };
}

type Controller = ReturnType<typeof useSecretsController>;

function DesktopSecrets({ s }: { s: Controller }) {
  const count = s.secretsList.length;
  const tools = (
    <div className="flex items-center gap-2">
      <ReloadButton onReload={s.loadData} />
      <span ref={s.addWrapRef} className="contents">
        <Button onClick={s.openAdd}>
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add secret
        </Button>
      </span>
    </div>
  );
  return (
    <Card className="overflow-hidden p-0 md:p-0">
      <CardHead title={`${count} ${count === 1 ? 'secret' : 'secrets'}`} right={tools} />
      {count === 0
        ? <EmptyState title="No secrets stored" action={<Button variant="secondary" onClick={s.openAdd}>Add secret</Button>} />
        : <SecretsTable secrets={s.secretsList} onDeleteClick={s.openDelete} />}
    </Card>
  );
}

function PhoneSecrets({ s }: { s: Controller }) {
  useTopBar({ onReload: s.loadData });
  return (
    <div className="pb-[88px]">
      {s.secretsList.length === 0
        ? <EmptyState title="No secrets stored" />
        : <SecretsList secrets={s.secretsList} onDeleteClick={s.openDelete} />}
      <span ref={s.addWrapRef} className="contents">
        <FloatingButton label="Add secret" onClick={s.openAdd} />
      </span>
    </div>
  );
}

export function SecretsView({ secrets: initialSecrets = EMPTY_SECRETS }: SecretsViewProps) {
  const s = useSecretsController(initialSecrets);
  const Body = s.isPhone ? PhoneSecrets : DesktopSecrets;

  return (
    <div className="space-y-4">
      {s.errorMessage && (
        <Note tone="red" action={<Button variant="tertiary" size="small" onClick={() => s.setErrorMessage(null)}>Dismiss</Button>}>
          {s.errorMessage}
        </Note>
      )}
      {s.isUnauthorized ? <span className="text-gray-900">--</span> : <Body s={s} />}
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
