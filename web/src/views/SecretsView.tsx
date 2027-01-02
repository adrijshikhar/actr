import * as React from 'react';
import { Plus } from 'lucide-react';
import { fetchSecrets, isUnauthorizedError, type SecretMetadata } from '@/lib/api';
import { useTopBar } from '@/components/shell/TopBarSlots';
import { secretsAccess } from '@/context/useServers';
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

function useSecretsData(initialSecrets: SecretMetadata[], mayAsk: boolean) {
  const [secretsList, setSecretsList] = React.useState<SecretMetadata[]>(initialSecrets);
  const [errorMessage, setErrorMessage] = React.useState<string | null>(null);
  const [state, setState] = React.useState<'loading' | 'known' | 'failed'>(initialSecrets.length > 0 ? 'known' : 'loading');
  // The view reads the list itself: only its newest request may change it.
  const newestRef = React.useRef(0);

  const loadData = React.useCallback(async () => {
    if (!mayAsk) return;
    const seq = ++newestRef.current;
    try {
      const data = await fetchSecrets();
      if (seq !== newestRef.current) return;
      setSecretsList(data || []);
      setState('known');
      setErrorMessage(null);
    } catch (err) {
      if (seq !== newestRef.current || isUnauthorizedError(err)) return;
      setState('failed');
      setErrorMessage(extractErrorMessage(err, 'Failed to fetch secrets'));
    }
  }, [mayAsk]);

  React.useEffect(() => { void loadData(); }, [loadData]);

  return { secretsList, state, errorMessage, setErrorMessage, loadData };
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
  const access = secretsAccess(ctx?.servers);
  const data = useSecretsData(initialSecrets, !ctx?.isUnauthorized && access === 'yes');
  useSecretsContextSync(data.loadData, isAddOpen || Boolean(deleteTargetKey));
  React.useEffect(() => {
    if (access !== 'no') return;
    setIsAddOpen(false);
    setDeleteTargetKey(null);
  }, [access]);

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
    ...data, access, reloadRole: ctx?.servers?.reload, roleFailed: access === 'unknown' && Boolean(ctx?.servers?.asked),
    isUnauthorized: ctx?.isUnauthorized ?? false, isPhone: ctx?.isPhone ?? false, isAddOpen, setIsAddOpen,
    deleteTargetKey, setDeleteTargetKey, addWrapRef,
    existingKeys, openAdd, openDelete, notifyMutation, restoreDeleteFocus,
  };
}

type Controller = ReturnType<typeof useSecretsController>;

/** What stands in place of the list. */
function NoList({ s, action }: { s: Controller; action?: React.ReactNode }) {
  if (s.state === 'failed') return <p className="label-13 py-4 text-center text-gray-900">--</p>;
  return <EmptyState title="No secrets stored" action={action} />;
}

const hasList = (s: Controller) => s.state === 'loading' || (s.state === 'known' && s.secretsList.length > 0);

function DesktopSecrets({ s }: { s: Controller }) {
  const count = s.secretsList.length;
  const tools = (
    <div className="flex items-center gap-2">
      <ReloadButton onReload={s.loadData} />
      <span ref={s.addWrapRef} className="contents">
        <Button size="small" disabled={s.access !== 'yes'} onClick={s.openAdd}>
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add secret
        </Button>
      </span>
    </div>
  );
  const title = s.state === 'known' ? `${count} ${count === 1 ? 'secret' : 'secrets'}` : '--';
  return (
    <Card className="overflow-hidden p-0 md:p-0">
      <CardHead title={title} right={tools} />
      {hasList(s)
        ? <SecretsTable secrets={s.secretsList} loading={s.state === 'loading'} onDeleteClick={s.openDelete} />
        : <NoList s={s} action={<Button variant="secondary" onClick={s.openAdd}>Add secret</Button>} />}
    </Card>
  );
}

function PhoneSecrets({ s }: { s: Controller }) {
  useTopBar({ onReload: s.loadData });
  return (
    <div className="pb-[88px]">
      {hasList(s)
        ? <SecretsList secrets={s.secretsList} loading={s.state === 'loading'} onDeleteClick={s.openDelete} />
        : <NoList s={s} />}
      <span ref={s.addWrapRef} className="contents">
        <FloatingButton label="Add secret" disabled={s.access !== 'yes'} onClick={s.openAdd} />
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
      {s.isUnauthorized ? <span className="text-gray-900">--</span>
        : s.access === 'no' ? <Card><EmptyState title="Needs an admin key" /></Card>
        : s.roleFailed ? (
          <Note tone="red" action={<Button variant="tertiary" size="small" onClick={() => void s.reloadRole?.()}>Try again</Button>}>
            Could not check what your key may do.
          </Note>
        )
        : <Body s={s} />}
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
