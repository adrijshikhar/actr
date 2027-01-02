import { Play } from '@/components/animate-ui/icons/play';
import { Button } from '@/components/ui/button';
import { Note } from '@/components/ui/note';
import { useAppContext } from '@/context/AppContext';
import { isStoppedServiceState } from '@/lib/daemon';

function Command({ children }: { children: React.ReactNode }) {
  return <code className="label-13-mono break-all text-gray-1000">{children}</code>;
}

function AccessTokenNote() {
  return (
    <Note tone="red" filled title="Access token needed">
      <p>
        Open the dashboard once as{' '}
        <span className="block md:inline"><Command>{`${window.location.origin}/?token=YOUR_TOKEN`}</Command></span>
      </p>
      <p className="mt-2 md:mt-0">
        No token? On that computer, run <Command>actr web stop</Command> and then <Command>actr web start</Command>
      </p>
    </Note>
  );
}

function StoppedNote() {
  const { isPhone, serviceActionPending, handleStartDaemon } = useAppContext();
  const start = (
    <Button
      variant="primary"
      size={isPhone ? 'large' : 'small'}
      className={isPhone ? 'w-full' : undefined}
      onClick={() => void handleStartDaemon()}
      pending={serviceActionPending}
      pendingLabel="Starting…"
    >
      {isPhone && <Play size={16} strokeWidth={2.25} aria-hidden="true" />}
      Start daemon
    </Button>
  );

  if (isPhone) {
    return (
      <div className="flex shrink-0 flex-col gap-3">
        <Note tone="red" filled title="Daemon is stopped">Jobs will not run until you start it.</Note>
        {start}
      </div>
    );
  }
  return (
    <Note tone="red" filled title="Daemon is stopped" action={start}>
      Jobs will not run. Start it here, or run <Command>actr service start</Command>
    </Note>
  );
}

function useShowStopped(): boolean {
  const { runners, status, runsSnapshotReady, totalRunsCount, serviceStatus, isLoading, serviceActionPending } =
    useAppContext();
  // A first start has its own empty state on the Dashboard.
  const isFirstStart =
    runsSnapshotReady && status?.total_runners === 0 && runners.length === 0 && totalRunsCount === 0;
  return (
    !isLoading && !isFirstStart && !serviceActionPending && !status?.daemon_connected &&
    isStoppedServiceState(serviceStatus?.status) && serviceStatus?.status !== 'not installed'
  );
}

export function ShellBanners() {
  const { isUnauthorized, requestError } = useAppContext();
  const showStopped = useShowStopped();

  if (isUnauthorized) return <AccessTokenNote />;
  return (
    <>
      {showStopped && <StoppedNote />}
      {requestError && <Note tone="red">Failed to communicate with actr daemon: {requestError}</Note>}
    </>
  );
}
