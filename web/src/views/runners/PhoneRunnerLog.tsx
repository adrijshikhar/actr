import * as React from 'react';
import { useTopBar } from '@/components/shell/TopBarSlots';
import { LogBody } from './LogBody';
import { PhoneLogTools } from './PhoneLogTools';
import { zoneLine } from './logFormat';
import { phoneRunnerRow } from './runnerRows';
import { RUNNER_TEXTS, useRunnerLogPanel, type RunnerLogProps } from './useRunnerLogPanel';

interface PhoneRunnerLogProps extends RunnerLogProps {
  onBack: () => void;
  onReload: () => void | Promise<void>;
}

/** Phone tab `runner-log`: edge to edge, with its own back arrow. */
export function PhoneRunnerLog(props: PhoneRunnerLogProps) {
  const { runners, timeMode, onBack, onReload } = props;
  const titleId = React.useId();
  const [node, setNode] = React.useState<HTMLDivElement | null>(null);
  const panel = useRunnerLogPanel(props, node);
  const { log, filters, changeFilters } = panel;
  const { state } = log;
  useTopBar({ onBack, onReload, sub: zoneLine(timeMode) });
  const count = `${state.entries.length}${state.hasOlder ? '+' : ''}`;

  return (
    <div className="-m-4 flex min-h-[400px] flex-1 flex-col contain-[size]">
      <h2 id={titleId} className="sr-only">Runner log</h2>
      <PhoneLogTools placeholder="Search entries" search={filters.q} onSearch={(q) => changeFilters({ q })}
        level={filters.level} onLevel={(level) => changeFilters({ level })}
        runner={{ value: filters.runner, names: runners, onChange: (runner) => changeFilters({ runner }) }}
        title="Filter entries" showLabel={state.loading ? 'Show entries' : `Show ${count} ${state.entries.length === 1 ? 'entry' : 'entries'}`}
        onClear={() => changeFilters({ level: '', runner: '' })} />
      <div className="flex min-h-0 flex-1 flex-col border-t bg-background-100">
        <LogBody log={log} node={node} setNode={setNode} texts={RUNNER_TEXTS} labelledBy={titleId} phone
          renderRow={(event) => phoneRunnerRow(event, timeMode, panel.dated)} filtered={panel.filtered}
          onClearFilters={panel.clearFilters} />
      </div>
    </div>
  );
}
