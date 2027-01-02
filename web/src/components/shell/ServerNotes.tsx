import * as React from 'react';
import { EditServerDialog } from '@/components/settings/ServerDialogs';
import { AdminOnly, useLocalRole } from '@/components/ui/admin-only';
import { Button } from '@/components/ui/button';
import { CommandBox } from '@/components/ui/controls';
import { Note, type NoteProps } from '@/components/ui/note';
import { useAppContext } from '@/context/AppContext';
import { isNewerVersion } from '@/lib/format';
import { chooseServer } from '@/lib/server';

interface ActionNoteProps extends Omit<NoteProps, 'action'> {
  label: string;
  allowed?: boolean;
  onClick: () => void;
}

/** On the phone the button stands large under the note. */
function ActionNote({ label, allowed = true, onClick, ...note }: ActionNoteProps) {
  const { isPhone } = useAppContext();
  const button = (
    <AdminOnly allowed={allowed}>
      <Button
        variant={isPhone ? 'primary' : 'secondary'}
        size={isPhone ? 'large' : 'small'}
        className={isPhone ? 'w-full' : undefined}
        onClick={onClick}
      >
        {label}
      </Button>
    </AdminOnly>
  );
  if (!isPhone) return <Note {...note} action={button} />;
  return (
    <div className="flex shrink-0 flex-col gap-3">
      <Note {...note} />
      {button}
    </div>
  );
}

/** What is wrong with the chosen server. */
export function ServerNotes() {
  const { serverProblem, servers, isPhone, refreshAll, reloadUpdate } = useAppContext();
  const [editing, setEditing] = React.useState(false);
  const admin = useLocalRole() === 'admin';
  const { label: name, reload, info, local } = servers;

  // What was asked while the server was away is asked again.
  const had = React.useRef(false);
  React.useEffect(() => {
    if (serverProblem) {
      had.current = true;
    } else if (had.current) {
      had.current = false;
      void reload();
      void reloadUpdate();
    }
  }, [serverProblem, reload, reloadUpdate]);

  const tryAgain = () => void refreshAll();
  // Without its entry in the list there is nothing to edit.
  const listed = servers.saved.some((s) => s.name === servers.chosen);

  switch (serverProblem) {
    case 'no_answer':
      return (
        <ActionNote tone="red" filled title={`${name} does not answer`} label="Try again" onClick={tryAgain}>
          Is it switched on, and are you in the same network? Has its address changed? Edit it in Settings {'>'} Servers.
        </ActionNote>
      );
    case 'wrong_key':
      return (
        <>
          <ActionNote
            tone="red"
            filled
            title={`${name} does not accept the saved key`}
            label={listed ? 'Edit server' : 'Try again'}
            allowed={!listed || admin}
            onClick={listed ? () => setEditing(true) : () => { void reload(); tryAgain(); }}
          >
            Change it in Settings {'>'} Servers.
          </ActionNote>
          <EditServerDialog name={editing ? servers.chosen : null} isPhone={isPhone} onClose={() => setEditing(false)} />
        </>
      );
    case 'login_local':
      return (
        <ActionNote tone="amber" title="Run actr web to log in" label="Try again" onClick={tryAgain}>
          <CommandBox command="actr web" size="small" className="mt-2" />
        </ActionNote>
      );
    case 'unknown_server':
      return (
        <ActionNote tone="amber" label="Open host" onClick={() => chooseServer('')}>
          {name} is not in your list
        </ActionNote>
      );
    default:
      if (!isNewerVersion(info?.web_version ?? '', local?.web_version ?? '')) return null;
      return <Note tone="blue">{name} has a newer actr. Update this machine to see everything.</Note>;
  }
}
