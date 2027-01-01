import * as React from 'react';
import { ArrowDown } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Dialog, DialogContent } from '@/components/ui/dialog';
import { TooltipProvider } from '@/components/ui/tooltip';
import type { LogTimeMode } from '@/lib/format';
import { EMPTY_RUNNER_FILTERS } from './runnerEventsApi';
import { runnerEventsAsText, RunnerLogRows, RunnerLogSkeleton } from './RunnerLogRows';
import { RunnerLogToolbar } from './RunnerLogToolbar';
import { useRunnerLog } from './useRunnerLog';
import { useLogOnScreen, useRunnerLogViewport } from './useRunnerLogViewport';

interface RunnerLogPanelProps {
  runners: string[];
  daemonRunning: boolean;
  timeMode: LogTimeMode;
  phone: boolean;
  refreshRef: React.RefObject<(() => void) | null>;
}

function useRunnerLogPanelState({ refreshRef, phone, timeMode }: RunnerLogPanelProps) {
  const titleId = React.useId();
  const [filters, setFilters] = React.useState(EMPTY_RUNNER_FILTERS);
  const [fullScreen, setFullScreen] = React.useState(false);
  const [copyMessage, setCopyMessage] = React.useState('');
  const [node, setNode] = React.useState<HTMLDivElement | null>(null);
  const embeddedButton = React.useRef<HTMLButtonElement>(null);
  const onScreen = useLogOnScreen(node);
  const { state, session, reload } = useRunnerLog(filters, onScreen);
  const view = useRunnerLogViewport(node, state, phone, session, reload);

  React.useEffect(() => {
    refreshRef.current = reload;
    return () => {
      if (refreshRef.current === reload) refreshRef.current = null;
    };
  }, [refreshRef, reload]);

  function changeFilters(next: typeof filters) {
    setCopyMessage('');
    setFilters(next);
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(runnerEventsAsText(state.entries, timeMode));
      setCopyMessage('Runner log copied.');
    } catch {
      setCopyMessage('Could not copy the runner log.');
    }
  }
  return { titleId, filters, changeFilters, fullScreen, setFullScreen, copyMessage, copy, embeddedButton, state, view, setNode, reload };
}

export function RunnerLogPanel(props: RunnerLogPanelProps) {
  const c = useRunnerLogPanelState(props);
  const body = <RunnerLogContent {...props} controller={c} />;
  return (
    <TooltipProvider delayDuration={200}>
      {c.fullScreen ? (
        <Dialog open onOpenChange={(open) => c.setFullScreen(open)}>
          <DialogContent aria-labelledby={c.titleId} aria-describedby={undefined} onCloseAutoFocus={(event) => {
            event.preventDefault();
            c.embeddedButton.current?.focus({ preventScroll: true });
          }} className="left-0 top-0 flex h-dvh w-screen max-w-none translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-none p-0">
            {body}
          </DialogContent>
        </Dialog>
      ) : (
        <Card className="flex min-h-[360px] flex-1 flex-col overflow-hidden p-0 md:-mb-2 md:min-h-[240px]">
          {body}
        </Card>
      )}
    </TooltipProvider>
  );
}

function RunnerLogContent(props: RunnerLogPanelProps & { controller: ReturnType<typeof useRunnerLogPanelState> }) {
  const { controller: c, runners, daemonRunning, timeMode, phone } = props;
  return (
    <>
      <RunnerLogToolbar titleId={c.titleId} runners={runners} filters={c.filters} setFilters={c.changeFilters}
        live={daemonRunning && c.state.connected} fullScreen={c.fullScreen} toggleFullScreen={() => c.setFullScreen(!c.fullScreen)}
        screenButton={c.fullScreen ? null : c.embeddedButton} copy={() => void c.copy()} copyDisabled={!c.state.entries.length} />
      {c.state.failed && (
        <div className="flex shrink-0 flex-wrap items-center gap-2 border-b border-actr-border px-4 py-2 text-[13px]" role="alert">
          <span>The runner log could not be loaded.</span>
          <Button variant="outline" size={phone ? 'phone' : 'default'} onClick={c.reload}>Try again</Button>
        </div>
      )}
      <div className="relative flex min-h-0 flex-1 flex-col">
        <div ref={c.setNode} role="log" aria-labelledby={c.titleId} aria-live="off" aria-busy={c.state.loading || undefined}
          tabIndex={0} onScroll={c.view.onScroll} className="min-h-0 flex-1 overflow-y-auto overscroll-contain [overflow-anchor:none] focus-visible:outline focus-visible:-outline-offset-2 focus-visible:outline-actr-accent">
          <RunnerLogRows rows={c.state} timeMode={timeMode} allRunners={c.state.allRunners} {...c.view.rows} />
          {!c.state.entries.length && !c.state.failed && <RunnerLogEmptyContent controller={c} phone={phone} />}
        </div>
        {c.state.newCount > 0 && (
          <Button variant="outline" size={phone ? 'phone' : 'default'} onClick={c.view.jumpToNewest}
            className="absolute bottom-3 right-3 md:right-24">
            <ArrowDown className="size-3.5" aria-hidden="true" />
            {c.state.newCount} {c.state.newCount === 1 ? 'new entry' : 'new entries'}
          </Button>
        )}
        <p role="status" className="sr-only">{c.copyMessage}</p>
      </div>
    </>
  );
}

function RunnerLogEmptyContent({ controller: c, phone }: {
  controller: ReturnType<typeof useRunnerLogPanelState>;
  phone: boolean;
}) {
  if (c.state.loading) {
    return (
      <div className="h-full overflow-hidden">
        {Array.from({ length: c.view.skeletonCount }, (_, index) => <RunnerLogSkeleton key={index} rowHeight={c.view.rows.rowHeight} />)}
      </div>
    );
  }
  return (
    <div className="grid h-full min-h-24 content-center justify-items-center gap-2 px-4 py-4 text-center text-[13px]" role="status">
      {Object.values(c.filters).some(Boolean) ? (
        <>
          <p>No entries match these filters.</p>
          <Button variant="outline" size={phone ? 'phone' : 'default'} onClick={() => c.changeFilters(EMPTY_RUNNER_FILTERS)}>
            Clear filters
          </Button>
        </>
      ) : (
        <>
          <h3 className="font-semibold text-actr-heading">No entries yet</h3>
          <p className="text-actr-muted-text">Entries appear when a runner connects or runs a job.</p>
        </>
      )}
    </div>
  );
}
