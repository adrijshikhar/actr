import { Trash2 } from 'lucide-react';
import { IconButton } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/controls';
import { ListRow } from '@/components/ui/phone';
import { providerLabel } from './helpers';
import type { SecretsTableProps } from './SecretsTable';

/** The phone list, edge to edge. */
export function SecretsList({ secrets, loading, onDeleteClick }: SecretsTableProps) {
  if (loading) {
    return (
      <div aria-busy="true" aria-label="Loading secrets" className="-mx-4 -mt-4 border-b bg-background-100">
        {[0, 1, 2, 3].map((row) => (
          <div key={row} className="flex h-14 flex-col justify-center gap-2 border-t px-4 first:border-t-0">
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-3 w-24" />
          </div>
        ))}
      </div>
    );
  }
  return (
    <div className="-mx-4 -mt-4 border-b bg-background-100">
      {secrets.map((secret) => (
        <ListRow
          key={secret.key}
          mono
          name={secret.key}
          sub={providerLabel(secret.provider)}
          className="border-t-0 [&+&]:border-t"
          end={
            <IconButton label={`Delete ${secret.key}`} icon={Trash2} size="phone" variant="tertiary"
              onClick={(e) => onDeleteClick(secret.key, e.currentTarget)} />
          }
        />
      ))}
    </div>
  );
}
