import * as React from 'react';
import { deleteSecret } from '@/lib/api';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { extractErrorMessage } from './helpers';

export interface DeleteSecretDialogProps {
  targetKey: string | null;
  isPhone: boolean;
  onClose: () => void;
  onDeleted: (key: string) => Promise<void> | void;
  onRestoreFocus: (deleted: boolean) => void;
}

function DeleteSecretBody({ targetKey }: { targetKey: string | null }) {
  return (
    <DialogHeader>
      <DialogTitle>Delete secret</DialogTitle>
      <DialogDescription asChild>
        <div className="space-y-1.5 pt-1">
          <div className="font-mono text-[13px] leading-[20px] font-semibold text-actr-heading">
            {targetKey}
          </div>
          <p className="text-[13px] leading-[20px] text-actr-muted-text">
            It will be deleted for good. Runs that use it may fail.
          </p>
        </div>
      </DialogDescription>
    </DialogHeader>
  );
}

function useDeleteSecretAction(
  targetKey: string | null,
  onDeleted: DeleteSecretDialogProps['onDeleted'],
  onClose: () => void
) {
  const wasDeletedRef = React.useRef(false);
  const [deleting, setDeleting] = React.useState(false);
  const [deleteError, setDeleteError] = React.useState<string | null>(null);

  React.useEffect(() => {
    setDeleteError(null);
    if (targetKey) wasDeletedRef.current = false;
  }, [targetKey]);

  const confirmDelete = async () => {
    if (!targetKey) return;
    try {
      setDeleting(true);
      setDeleteError(null);
      await deleteSecret(targetKey);
      wasDeletedRef.current = true;
      await onDeleted(targetKey);
      onClose();
    } catch (err) {
      setDeleteError(extractErrorMessage(err, 'Failed to delete secret.'));
    } finally {
      setDeleting(false);
    }
  };

  return { wasDeletedRef, deleting, deleteError, confirmDelete };
}

export function DeleteSecretDialog({
  targetKey,
  isPhone,
  onClose,
  onDeleted,
  onRestoreFocus,
}: DeleteSecretDialogProps) {
  const cancelBtnRef = React.useRef<HTMLButtonElement | null>(null);
  const { wasDeletedRef, deleting, deleteError, confirmDelete } = useDeleteSecretAction(
    targetKey,
    onDeleted,
    onClose
  );
  const size = isPhone ? 'phone' : 'default';
  const handleOpenChange = (open: boolean) => { if (!open && !deleting) onClose(); };

  return (
    <Dialog open={Boolean(targetKey)} onOpenChange={handleOpenChange}>
      <DialogContent
        onOpenAutoFocus={(e) => { e.preventDefault(); cancelBtnRef.current?.focus(); }}
        onCloseAutoFocus={(e) => { e.preventDefault(); onRestoreFocus(wasDeletedRef.current); }}
        onEscapeKeyDown={(e) => { if (deleting) e.preventDefault(); }}
        onPointerDownOutside={(e) => { if (deleting) e.preventDefault(); }}
      >
        <DeleteSecretBody targetKey={targetKey} />
        {deleteError && <p role="alert" className="text-[12px] leading-[16px] text-actr-err">{deleteError}</p>}
        <DialogFooter>
          <Button ref={cancelBtnRef} type="button" variant="outline" size={size} disabled={deleting} onClick={() => handleOpenChange(false)}>
            Cancel
          </Button>
          <Button type="button" variant="danger" size={size} pending={deleting} pendingLabel="Deleting…" onClick={() => void confirmDelete()}>
            Delete secret
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
