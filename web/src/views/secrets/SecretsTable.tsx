import { KeyRound, Trash2 } from 'lucide-react';
import type { SecretMetadata } from '@/lib/api';
import { IconButton } from '@/components/ui/button';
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
  onDeleteClick: (key: string, trigger: HTMLButtonElement) => void;
}

function SecretRow({ secret, onDeleteClick }: { secret: SecretMetadata } & Pick<SecretsTableProps, 'onDeleteClick'>) {
  return (
    <TableRow className="h-[52px]">
      <TableCell className="max-w-0">
        <div className="flex min-w-0 items-center gap-2" title={secret.key}>
          <KeyRound className="h-4 w-4 flex-shrink-0 text-gray-900" aria-hidden="true" />
          <span className="label-13-mono truncate">{secret.key}</span>
        </div>
      </TableCell>
      <TableCell className="text-gray-900">{providerLabel(secret.provider)}</TableCell>
      <TableCell className="text-right">
        <IconButton label={`Delete ${secret.key}`} icon={Trash2} onClick={(e) => onDeleteClick(secret.key, e.currentTarget)} />
      </TableCell>
    </TableRow>
  );
}

export function SecretsTable({ secrets, onDeleteClick }: SecretsTableProps) {
  return (
    <Table>
      <TableHeader>
        <tr>
          <TableHead className="w-2/5">Key</TableHead>
          <TableHead>Stored in</TableHead>
          <TableHead className="w-[72px]"><span className="sr-only">Actions</span></TableHead>
        </tr>
      </TableHeader>
      <TableBody>
        {secrets.map((secret) => <SecretRow key={secret.key} secret={secret} onDeleteClick={onDeleteClick} />)}
      </TableBody>
    </Table>
  );
}
