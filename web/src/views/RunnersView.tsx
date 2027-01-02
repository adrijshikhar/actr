import * as React from 'react';
import { TopBarExtra } from '@/components/shell/TopBarSlots';
import { Card } from '@/components/ui/card';
import type { RunnerInfo } from '@/lib/api';
import { useIsPhone } from '@/context/useToastController';
import { resolveDaemonRunning } from './dashboard/dashboardUtils';
import { PhoneRunnerLog } from './runners/PhoneRunnerLog';
import { RunnerCards, RunnerLogLink, slotTexts } from './runners/RunnerCards';
import { RunnerLogPanel } from './runners/RunnerLogPanel';
import { isDaemonStopped, useOptionalAppContext } from './runners/useOptionalAppContext';

export interface RunnersViewProps {
  runners: RunnerInfo[];
  onRefresh: () => void | Promise<void>;
  isLoading?: boolean;
  isUnauthorized?: boolean;
}

function useRegisterRefresh(
  ref: React.MutableRefObject<(() => void | Promise<void>) | null> | undefined,
  onRefresh: () => void | Promise<void>
) {
  React.useEffect(() => {
    if (!ref) return;
    const handler = () => onRefresh();
    ref.current = handler;
    return () => {
      if (ref.current === handler) ref.current = null;
    };
  }, [ref, onRefresh]);
}

function useRunnersState({ runners, onRefresh, isLoading, isUnauthorized }: RunnersViewProps) {
  const context = useOptionalAppContext();
  const narrow = useIsPhone();
  const refreshLogRef = React.useRef<(() => void) | null>(null);
  const refresh = React.useCallback(() => {
    refreshLogRef.current?.();
    return onRefresh();
  }, [onRefresh]);
  useRegisterRefresh(context?.refreshHandlerRef, refresh);
  const stopped = isDaemonStopped(context);
  const texts = runners.length
    ? slotTexts(runners, context?.status?.max_concurrent_jobs, context?.status?.active_jobs)
    : null;
  return {
    context, refresh, refreshLogRef, stopped, texts,
    phone: context?.isPhone ?? narrow,
    unauthorized: isUnauthorized ?? context?.isUnauthorized ?? false,
    loading: isLoading ?? (context?.isLoading && runners.length === 0) ?? false,
    names: [...new Set(runners.map(({ name }) => name).filter((name) => name && name !== 'daemon'))],
    timeMode: context?.logTimes ?? ('utc' as const),
    daemonRunning: resolveDaemonRunning(context?.status ?? null, context?.serviceStatus ?? null),
  };
}

export function RunnersView(props: RunnersViewProps) {
  const runners = props.runners ?? [];
  const view = useRunnersState({ ...props, runners });
  const { context, phone, stopped, texts, timeMode, loading } = view;

  if (view.unauthorized) {
    return <Card className="label-14 flex min-h-[230px] items-center justify-center text-gray-900">--</Card>;
  }
  if (phone && context?.activeTab === 'runner-log') {
    return (
      <PhoneRunnerLog runners={view.names} timeMode={timeMode} refreshRef={view.refreshLogRef}
        onBack={() => context.setActiveTab('runners')} onReload={view.refresh} />
    );
  }
  const cards = <RunnerCards runners={runners} loading={loading} stopped={stopped} phone={phone} />;
  if (phone) {
    const summary = stopped ? 'Daemon is stopped' : texts?.slots;
    return (
      <div className="flex shrink-0 flex-col gap-4">
        {summary && <p className="label-14 tabular-nums text-gray-900">{summary}</p>}
        {cards}
        <RunnerLogLink runners={runners} timeMode={timeMode} onOpen={() => context?.setActiveTab('runner-log')} />
      </div>
    );
  }
  return (
    <div className="flex flex-1 flex-col gap-6">
      {texts && (
        <TopBarExtra>
          <div className="label-14 flex shrink-0 items-baseline gap-4 tabular-nums text-gray-900">
            {stopped ? <span>Daemon is stopped</span> : <><span>{texts.slots}</span><span>{texts.runners}</span></>}
          </div>
        </TopBarExtra>
      )}
      {cards}
      <RunnerLogPanel runners={view.names} daemonRunning={view.daemonRunning} timeMode={timeMode} refreshRef={view.refreshLogRef} />
    </div>
  );
}
