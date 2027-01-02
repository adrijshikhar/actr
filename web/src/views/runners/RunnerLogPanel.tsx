import * as React from 'react';
import { Card } from '@/components/ui/card';
import { Dialog, DialogContent } from '@/components/ui/dialog';
import { LogBody } from './LogBody';
import { runnerEventsAsText, runnerRow } from './runnerRows';
import { RunnerLogToolbar } from './RunnerLogToolbar';
import { RUNNER_TEXTS, useRunnerLogPanel, type RunnerLogProps } from './useRunnerLogPanel';

/** Desktop: the card on the Runners page, or the same over the whole window. */
export function RunnerLogPanel(props: RunnerLogProps & { daemonRunning: boolean }) {
  const { runners, daemonRunning, timeMode } = props;
  const titleId = React.useId();
  const [fullScreen, setFullScreen] = React.useState(false);
  const embeddedButton = React.useRef<HTMLButtonElement>(null);
  const panel = useRunnerLogPanel(props);
  const { log, clipboard } = panel;
  const { state } = log;
  const { setNode } = panel;
  // While the full-screen log fades out, the card is already back: the one that leaves must not take its node away.
  const attachNode = React.useCallback((node: HTMLDivElement | null) => { if (node) setNode(node); }, [setNode]);

  // The button that opened the full screen is a new one when the card comes back, so the dialog cannot return the focus.
  // Not a layout effect: the dialog's focus trap is released only after those.
  const wasFullScreen = React.useRef(false);
  React.useEffect(() => {
    if (wasFullScreen.current && !fullScreen) embeddedButton.current?.focus({ preventScroll: true });
    wasFullScreen.current = fullScreen;
  }, [fullScreen]);

  const body = (
    <>
      <RunnerLogToolbar titleId={titleId} runners={runners} filters={panel.filters} setFilters={panel.changeFilters}
        live={daemonRunning && state.connected} loading={state.loading} reload={log.reload}
        fullScreen={fullScreen} toggleFullScreen={() => setFullScreen(!fullScreen)}
        screenButton={fullScreen ? null : embeddedButton} copied={clipboard.copied}
        copy={() => void clipboard.copy(runnerEventsAsText(state.entries, timeMode))} copyDisabled={!state.entries.length} />
      <LogBody log={log} node={panel.node} setNode={attachNode} texts={RUNNER_TEXTS} labelledBy={titleId} phone={false}
        renderRow={(event) => runnerRow(event, timeMode, panel.dated)} filtered={panel.filtered}
        onClearFilters={panel.clearFilters} copyMessage={clipboard.message} />
    </>
  );
  return (
    <>
      {!fullScreen && <Card className="flex min-h-[240px] flex-1 flex-col overflow-hidden p-0 md:p-0 contain-[size]">{body}</Card>}
      <Dialog open={fullScreen} onOpenChange={setFullScreen}>
        <DialogContent aria-labelledby={titleId} aria-describedby={undefined} onCloseAutoFocus={(event) => event.preventDefault()}
          className="m-0 flex h-dvh max-h-none w-screen max-w-none flex-col gap-0 overflow-hidden rounded-none border-0 p-0">
          {body}
        </DialogContent>
      </Dialog>
    </>
  );
}
