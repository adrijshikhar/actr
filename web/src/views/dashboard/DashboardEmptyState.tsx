import { Terminal } from 'lucide-react';
import { ActionLink } from '@/components/ui/card';
import { CommandBox } from '@/components/ui/controls';
import { EmptyState } from '@/components/ui/empty-state';
import { useOtherServer } from '@/components/ui/server-title';

export function NoRunsState({ onGetStarted }: { onGetStarted: () => void }) {
  return (
    <EmptyState
      title="No runs yet"
      description={
        <>
          Push to a connected repository, or start a workflow that has{' '}
          <code className="label-13-mono text-gray-1000">runs-on: self-hosted</code>
        </>
      }
      action={<ActionLink label="Get started" onClick={onGetStarted} />}
      className="md:[@media(max-height:799px)]:py-6"
    />
  );
}

export function FirstStartState({ isPhone, onGetStarted }: { isPhone: boolean; onGetStarted: () => void }) {
  const other = useOtherServer();
  const here = isPhone
    ? 'Run this on the computer, in the folder of the repository:'
    : 'Run this in the folder of the repository:';
  return (
    <EmptyState
      icon={<Terminal strokeWidth={1.5} />}
      title="Connect a repository"
      description={other ? <span className="[overflow-wrap:anywhere]">{`Run this on ${other}, in the folder of the repository:`}</span> : here}
      action={
        isPhone ? (
          <CommandBox command="actr register" className="w-full" />
        ) : (
          <div className="flex flex-col items-center gap-4">
            <CommandBox command="actr register" className="w-80" />
            <ActionLink label="Get started" onClick={onGetStarted} />
          </div>
        )
      }
      className={isPhone ? 'w-full' : 'md:[@media(max-height:799px)]:py-6'}
    />
  );
}
