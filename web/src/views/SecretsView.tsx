import React, { useState, useEffect, useCallback, useRef } from 'react';
import {
  KeyRound,
  Plus,
  Trash2,
  Shield,
  RotateCcw,
  Eye,
  EyeOff,
  Lock,
} from 'lucide-react';
import {
  fetchSecrets,
  createSecret,
  deleteSecret,
  ApiError,
  type SecretMetadata,
} from '@/lib/api';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { ModalDialog } from '@/components/ui/ModalDialog';
import { StateBanner } from '@/components/ui/StateBanner';
import { EmptyState } from '@/components/ui/EmptyState';
import { SkeletonTableRows } from '@/components/ui/Skeleton';
import { cn, formatRelativeTime } from '@/lib/utils';

export interface SecretsViewProps {
  onAuthRequired?: () => void;
}

export function SecretsView({ onAuthRequired }: SecretsViewProps) {
  const [secretsList, setSecretsList] = useState<SecretMetadata[]>([]);
  const [loading, setLoading] = useState(true);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);

  const [isAddOpen, setIsAddOpen] = useState(false);
  const [newKey, setNewKey] = useState('');
  const [newValue, setNewValue] = useState('');
  const [showValue, setShowValue] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const [deleteTargetKey, setDeleteTargetKey] = useState<string | null>(null);
  const [deleting, setDeleting] = useState(false);

  const abortRef = useRef<AbortController | null>(null);
  const bannerTimerRef = useRef<number | null>(null);
  const onAuthRequiredRef = useRef(onAuthRequired);
  onAuthRequiredRef.current = onAuthRequired;

  useEffect(() => {
    return () => {
      abortRef.current?.abort();
      if (bannerTimerRef.current !== null) {
        window.clearTimeout(bannerTimerRef.current);
      }
    };
  }, []);

  const showSuccessBanner = useCallback((msg: string) => {
    setSuccessMessage(msg);
    if (bannerTimerRef.current !== null) {
      window.clearTimeout(bannerTimerRef.current);
    }
    bannerTimerRef.current = window.setTimeout(() => {
      bannerTimerRef.current = null;
      setSuccessMessage(null);
    }, 3500);
  }, []);

  const loadData = useCallback(async () => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    setLoading(true);
    try {
      const data = await fetchSecrets(controller.signal);
      if (controller.signal.aborted) return;
      setSecretsList(data || []);
      setErrorMessage(null);
    } catch (err: unknown) {
      if (controller.signal.aborted) return;
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
        return;
      }
      setErrorMessage(err instanceof Error ? err.message : 'Failed to fetch secrets');
    } finally {
      if (!controller.signal.aborted) {
        setLoading(false);
      }
    }
  }, []);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const handleAddSecret = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmedKey = newKey.trim();
    const trimmedValue = newValue.trim();
    if (!trimmedKey || !trimmedValue) {
      setErrorMessage('Secret key and value are required.');
      return;
    }

    try {
      setSubmitting(true);
      setErrorMessage(null);
      await createSecret(trimmedKey, trimmedValue, 'global');
      showSuccessBanner(`Secret "${trimmedKey}" securely stored.`);
      setNewKey('');
      setNewValue('');
      setShowValue(false);
      setIsAddOpen(false);
      await loadData();
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
        return;
      }
      setErrorMessage(err instanceof Error ? err.message : 'Failed to create secret');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDeleteSecret = async () => {
    if (!deleteTargetKey) return;
    const keyToDelete = deleteTargetKey;
    try {
      setDeleting(true);
      setErrorMessage(null);
      await deleteSecret(keyToDelete);
      showSuccessBanner(`Secret "${keyToDelete}" removed.`);
      setDeleteTargetKey(null);
      await loadData();
    } catch (err: unknown) {
      if (err instanceof ApiError && err.status === 401) {
        onAuthRequiredRef.current?.();
        return;
      }
      setErrorMessage(err instanceof Error ? err.message : 'Failed to delete secret');
    } finally {
      setDeleting(false);
    }
  };

  return (
    <div className="space-y-5">
      {/* Header Bar */}
      <div className="rounded-geist bg-surface-1 border border-border card-pad flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
        <div>
          <div className="flex items-center gap-2.5">
            <Shield className="w-5 h-5 text-accent-foreground" />
            <h2 className="text-[16px] leading-[22px] font-semibold text-foreground tracking-tight">
              Secrets Vault
            </h2>
            <Badge variant="neutral" className="font-mono tabular-nums text-[12px]">
              {secretsList.length}
            </Badge>
          </div>
          <p className="text-[12px] text-foreground-secondary mt-1">
            Encrypted environment variables and credentials injected into workflow runner jobs at runtime.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={loadData}
            disabled={loading}
          >
            <RotateCcw className={cn('w-3.5 h-3.5', loading && 'animate-spin')} />
            <span>Refresh</span>
          </Button>

          <Button
            type="button"
            variant="primary"
            size="sm"
            onClick={() => {
              setErrorMessage(null);
              setIsAddOpen(true);
            }}
          >
            <Plus className="w-3.5 h-3.5" />
            <span>Add Secret</span>
          </Button>
        </div>
      </div>

      {/* Notifications */}
      {errorMessage && (
        <StateBanner
          variant="error"
          message={errorMessage}
          onDismiss={() => setErrorMessage(null)}
          onRetry={loadData}
        />
      )}

      {successMessage && (
        <StateBanner
          variant="ok"
          message={successMessage}
          onDismiss={() => setSuccessMessage(null)}
        />
      )}

      {/* Secrets Table */}
      {!loading && secretsList.length === 0 ? (
        <EmptyState
          icon={Lock}
          title="No Secrets in Vault"
          description="No secrets have been added yet. Add tokens, API keys, or deploy credentials to make them available in runner jobs."
          actionLabel="Add First Secret"
          onAction={() => {
            setErrorMessage(null);
            setIsAddOpen(true);
          }}
        />
      ) : (
        <div className="rounded-geist bg-surface-1 border border-border overflow-x-auto">
          <table className="w-full text-left border-collapse text-[13px]">
            <thead>
              <tr className="border-b border-border bg-surface-2 text-[12px] font-medium text-muted-foreground">
                <th scope="col" className="px-4 py-2.5">
                  Secret Key
                </th>
                <th scope="col" className="px-4 py-2.5">
                  Scope
                </th>
                <th scope="col" className="px-4 py-2.5">
                  Provider
                </th>
                <th scope="col" className="px-4 py-2.5">
                  Updated
                </th>
                <th scope="col" className="px-4 py-2.5 text-right">
                  Actions
                </th>
              </tr>
            </thead>
            <tbody className="font-mono">
              {loading && secretsList.length === 0 ? (
                <SkeletonTableRows rows={4} columns={5} />
              ) : (
                secretsList.map((sec) => (
                  <tr
                    key={sec.key}
                    className="row-density border-b border-border last:border-b-0 hover:bg-surface-2 transition-colors"
                  >
                    <td className="px-4 py-2.5 whitespace-nowrap">
                      <div className="flex items-center gap-2 font-semibold text-foreground">
                        <KeyRound className="w-3.5 h-3.5 text-accent-foreground flex-shrink-0" />
                        <span>{sec.key}</span>
                      </div>
                    </td>

                    <td className="px-4 py-2.5 whitespace-nowrap">
                      <Badge
                        variant={sec.scope?.startsWith('repo:') ? 'info' : 'neutral'}
                        className="font-mono text-[11px]"
                      >
                        {sec.scope || 'global'}
                      </Badge>
                    </td>

                    <td className="px-4 py-2.5 whitespace-nowrap">
                      <Badge variant="neutral" className="font-mono text-[11px]">
                        {sec.provider || 'local-vault'}
                      </Badge>
                    </td>

                    <td className="px-4 py-2.5 whitespace-nowrap font-mono tabular-nums text-[12px] text-muted-foreground">
                      {sec.updatedAt ? formatRelativeTime(sec.updatedAt) : 'configured'}
                    </td>

                    <td className="px-4 py-2.5 whitespace-nowrap text-right">
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        onClick={() => setDeleteTargetKey(sec.key)}
                        className="h-7 w-7 text-muted-foreground hover:text-status-err hover:bg-status-err-bg"
                        title={`Delete ${sec.key}`}
                        aria-label={`Delete secret ${sec.key}`}
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </Button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      )}

      {/* Add Secret Modal */}
      <ModalDialog
        open={isAddOpen}
        onClose={() => {
          if (!submitting) setIsAddOpen(false);
        }}
        closeDisabled={submitting}
        title="Add Secret"
        description="Stored globally across your configured vault."
      >
        <form id="add-secret-form" onSubmit={handleAddSecret} className="space-y-4">
          <div className="space-y-1.5">
            <label
              htmlFor="secret-key-input"
              className="text-[12px] font-medium text-foreground block"
            >
              Key Name <span className="text-status-err">*</span>
            </label>
            <Input
              id="secret-key-input"
              type="text"
              required
              disabled={submitting}
              value={newKey}
              onChange={(e) => setNewKey(e.target.value)}
              placeholder="e.g. GITHUB_TOKEN"
              className="font-mono"
            />
            <p className="text-[11px] text-muted-foreground">
              Uppercase alphanumeric with underscores.
            </p>
          </div>

          <div className="space-y-1.5">
            <label
              htmlFor="secret-value-input"
              className="text-[12px] font-medium text-foreground block"
            >
              Secret Value <span className="text-status-err">*</span>
            </label>
            <div className="relative">
              <Input
                id="secret-value-input"
                type={showValue ? 'text' : 'password'}
                required
                disabled={submitting}
                value={newValue}
                onChange={(e) => setNewValue(e.target.value)}
                placeholder="Enter confidential secret value…"
                className="pr-9 font-mono"
              />
              <button
                type="button"
                disabled={submitting}
                onClick={() => setShowValue((prev) => !prev)}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground disabled:opacity-50 cursor-pointer"
                aria-label={showValue ? 'Hide secret value' : 'Show secret value'}
              >
                {showValue ? (
                  <EyeOff className="w-3.5 h-3.5" />
                ) : (
                  <Eye className="w-3.5 h-3.5" />
                )}
              </button>
            </div>
          </div>

          <div className="flex items-center justify-end gap-2 pt-3 border-t border-border">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setIsAddOpen(false)}
              disabled={submitting}
            >
              Cancel
            </Button>
            <Button
              type="submit"
              variant="primary"
              size="sm"
              disabled={submitting}
            >
              {submitting ? 'Saving…' : 'Save Secret'}
            </Button>
          </div>
        </form>
      </ModalDialog>

      {/* Delete Confirmation Modal */}
      <ModalDialog
        open={Boolean(deleteTargetKey)}
        onClose={() => {
          if (!deleting) setDeleteTargetKey(null);
        }}
        closeDisabled={deleting}
        title="Delete Secret"
        footer={
          <>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setDeleteTargetKey(null)}
              disabled={deleting}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              size="sm"
              onClick={handleDeleteSecret}
              disabled={deleting}
            >
              {deleting ? 'Deleting…' : 'Delete Secret'}
            </Button>
          </>
        }
      >
        <p className="text-[13px] leading-5 text-foreground-secondary">
          Are you sure you want to permanently delete secret{' '}
          <span className="font-mono text-foreground font-semibold">
            {deleteTargetKey}
          </span>
          ? Workflow runs requiring this secret may fail.
        </p>
      </ModalDialog>
    </div>
  );
}
