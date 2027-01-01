import { KeyRound, Plus, Trash2 } from 'lucide-react';
import type { SecretMetadata } from '@/lib/api';
import { Button } from '@/components/ui/button';
import { EmptyState } from '@/components/ui/empty-state';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { Tooltip } from '@/components/ui/tooltip';

export interface SecretsTableProps {
  secrets: SecretMetadata[];
  isPhone: boolean;
  onAddClick: () => void;
  onDeleteClick: (key: string, trigger: HTMLButtonElement) => void;
}

function SecretRow({
  secret,
  isPhone,
  onDeleteClick,
}: {
  secret: SecretMetadata;
  isPhone: boolean;
  onDeleteClick: (key: string, trigger: HTMLButtonElement) => void;
}) {
  return (
    <TableRow className="h-12 hover:bg-actr-secondary">
      <TableCell className="w-[40%]">
        <Tooltip content={secret.key}>
          <div className="flex items-center gap-2.5 min-w-0" title={secret.key}>
            <KeyRound className="h-4 w-4 text-actr-muted-text flex-shrink-0" aria-hidden="true" />
            <span className="font-mono text-[13px] leading-[20px] font-semibold text-actr-heading truncate">
              {secret.key}
            </span>
          </div>
        </Tooltip>
      </TableCell>
      <TableCell className="text-[13px] leading-[20px] text-actr-muted-text truncate" title={secret.provider || '—'}>
        {secret.provider || '—'}
      </TableCell>
      <TableCell className="w-[60px] px-2 text-right">
        <Tooltip content={`Delete ${secret.key}`}>
          <Button
            variant="ghost"
            size={isPhone ? 'icon-phone' : 'icon'}
            onClick={(e) => onDeleteClick(secret.key, e.currentTarget)}
            aria-label={`Delete ${secret.key}`}
          >
            <Trash2 className="h-4 w-4" aria-hidden="true" />
          </Button>
        </Tooltip>
      </TableCell>
    </TableRow>
  );
}

function SecretsEmptyCard({ isPhone, onAddClick }: { isPhone: boolean; onAddClick: () => void }) {
  return (
    <div className="rounded-actr border border-actr-border bg-actr-surface overflow-hidden">
      <EmptyState
        title="No secrets stored"
        action={
          <Button variant="outline" size={isPhone ? 'phone' : 'default'} onClick={onAddClick}>
            <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Add secret</span>
          </Button>
        }
      />
    </div>
  );
}

export function SecretsTable({ secrets, isPhone, onAddClick, onDeleteClick }: SecretsTableProps) {
  if (secrets.length === 0) {
    return <SecretsEmptyCard isPhone={isPhone} onAddClick={onAddClick} />;
  }
  return (
    <div className="rounded-actr border border-actr-border bg-actr-surface overflow-hidden">
      <Table className="table-fixed">
        <TableHeader>
          <TableRow className="h-9 hover:bg-transparent">
            <TableHead className="w-[40%]">Key</TableHead>
            <TableHead>Stored in</TableHead>
            <TableHead className="w-[60px] px-2 text-right">
              <span className="sr-only">Actions</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {secrets.map((sec) => (
            <SecretRow key={sec.key} secret={sec} isPhone={isPhone} onDeleteClick={onDeleteClick} />
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
