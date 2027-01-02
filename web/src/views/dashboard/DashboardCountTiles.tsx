import { Activity, CircleX, History, Server } from 'lucide-react';
import { CountTile } from '@/components/ui/card';
import { RollingCount } from '@/components/ui/rolling-count';
import type { DashboardCounts } from './dashboardUtils';

function icon(Icon: typeof Activity) {
  return <Icon className="h-4 w-4" strokeWidth={1.5} />;
}

export function DashboardCountTiles({
  counts,
  isLoading,
  onOpenFailed,
}: {
  counts: DashboardCounts;
  isLoading: boolean;
  onOpenFailed: () => void;
}) {
  return (
    // Left out on a low window, so that the runs stay visible.
    <div className="grid shrink-0 grid-cols-2 gap-4 xl:grid-cols-4 [@media(max-height:799px)]:hidden">
      <CountTile label="Active jobs" figure={<RollingCount value={counts.active} />} icon={icon(Activity)} loading={isLoading} />
      <CountTile
        label="Failed in 24 hours"
        figure={<RollingCount value={counts.failed} />}
        icon={icon(CircleX)}
        highlightError={(counts.failed ?? 0) > 0}
        loading={isLoading}
        onClick={counts.failed !== null ? onOpenFailed : undefined}
      />
      <CountTile label="Runners" figure={<RollingCount value={counts.runners} />} icon={icon(Server)} loading={isLoading} />
      <CountTile label="Runs in history" figure={<RollingCount value={counts.total} />} icon={icon(History)} loading={isLoading} />
    </div>
  );
}
