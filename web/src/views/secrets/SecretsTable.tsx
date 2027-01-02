import { KeyRound, Trash2 } from 'lucide-react';
import type { SecretMetadata } from '@/lib/api';
import { IconButton } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/controls';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { providerLabel } from './helpers';

export interface SecretsTableProps {
  secrets: SecretMetadata[];
  /** Skeleton rows in place of the secrets. */
  loading?: boolean;
  onDeleteClick: (key: string, trigger: HTMLButtonElement) => void;
}

function SecretRow({ secret, onDeleteClick }: { secret: SecretMetadata } & Pick<SecretsTableProps, 'onDeleteClick'>) {
  return (
    <TableRow className="h-10">
      <TableCell className="max-w-0">
        <div className="flex min-w-0 items-center gap-2" title={secret.key}>
          <KeyRound className="h-4 w-4 shrink-0 text-gray-900" aria-hidden="true" />
          <span className="label-13-mono truncate">{secret.key}</span>
        </div>
      </TableCell>
      <TableCell className="text-gray-900">{providerLabel(secret.provider)}</TableCell>
      <TableCell className="text-right">
        <IconButton label={`Delete ${secret.key}`} icon={Trash2} size="tiny" onClick={(e) => onDeleteClick(secret.key, e.currentTarget)} />
      </TableCell>
    </TableRow>
  );
}

function LoadingRow() {
  return (
    <TableRow className="h-10">
      <TableCell><Skeleton className="h-4 w-40" /></TableCell>
      <TableCell><Skeleton className="h-4 w-28" /></TableCell>
      <TableCell />
    </TableRow>
  );
}

export function SecretsTable({ secrets, loading = false, onDeleteClick }: SecretsTableProps) {
  return (
    <div aria-busy={loading || undefined} aria-label={loading ? 'Loading secrets' : undefined}>
    <Table>
      <TableHeader>
        <tr>
          <TableHead className="w-2/5">Key</TableHead>
          <TableHead>Stored in</TableHead>
          <TableHead className="w-[60px]"><span className="sr-only">Actions</span></TableHead>
        </tr>
      </TableHeader>
      <TableBody>
        {loading
          ? [0, 1, 2, 3].map((row) => <LoadingRow key={row} />)
          : secrets.map((secret) => <SecretRow key={secret.key} secret={secret} onDeleteClick={onDeleteClick} />)}
      </TableBody>
    </Table>
    </div>
  );
}
