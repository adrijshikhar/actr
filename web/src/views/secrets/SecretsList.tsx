import { Trash2 } from 'lucide-react';
import { IconButton } from '@/components/ui/button';
import { ListRow } from '@/components/ui/phone';
import { providerLabel } from './helpers';
import type { SecretsTableProps } from './SecretsTable';

/** The phone list, edge to edge. */
export function SecretsList({ secrets, onDeleteClick }: SecretsTableProps) {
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
