import * as React from 'react';
import type { RunRecord } from '@/lib/api';

function newestStart(runs: RunRecord[]): string {
  return runs.reduce((max, run) => (run.started_at > max ? run.started_at : max), '');
}

/** Runs that started after everything already shown: only these fade in, older loaded rows do not. */
export function useNewRunIds(runs: RunRecord[], resetKey: string): ReadonlySet<string> {
  const [mark, setMark] = React.useState(() => ({
    runs, resetKey, newest: newestStart(runs), ids: new Set<string>(),
  }));
  if (mark.runs !== runs || mark.resetKey !== resetKey) {
    const keep = mark.resetKey === resetKey && mark.newest !== '';
    const added = keep ? runs.filter((run) => run.started_at > mark.newest).map((run) => run.id) : [];
    const newest = newestStart(runs);
    setMark({
      runs,
      resetKey,
      newest: keep && mark.newest > newest ? mark.newest : newest,
      ids: new Set(keep ? [...mark.ids, ...added] : []),
    });
  }
  return mark.ids;
}
