import { useMemo } from 'react';
import type { TelemetrySample } from '@/lib/api';
import { formatRate } from '@/lib/format';
import { Card } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/controls';
import { chartSpecs, toPoints, type ChartSpec } from './vitalsChartSpecs';
import type { Reading, Readings } from './vitalsReadings';
import { VitalsPlot, type VitalsPoint } from './VitalsPlot';

export interface VitalsChartsProps {
  samples: TelemetrySample[];
  readings: Readings;
  totalMemoryBytes?: number;
  hasActiveJob: boolean;
  isUnauthorized: boolean;
  isPhone: boolean;
  isLoading: boolean;
}

function NetworkLegend({ spec, latest }: { spec: ChartSpec; latest?: VitalsPoint }) {
  return (
    <div className="flex items-center gap-4">
      {spec.series.map((s) => (
        <span key={s.key} className="label-14 inline-flex items-center gap-1.5">
          <span className="h-2 w-2 rounded-full" style={{ background: s.color }} aria-hidden="true" />
          <span className="text-gray-900">{s.label}</span>
          <span className="tabular-nums text-gray-1000">{formatRate(latest?.[s.key])}</span>
        </span>
      ))}
    </div>
  );
}

function PlotArea({ spec, points, phone }: { spec: ChartSpec; points: VitalsPoint[]; phone: boolean }) {
  if (spec.empty) {
    return (
      <div className="label-14 flex h-full items-center justify-center text-center text-gray-900">
        {spec.empty}
      </div>
    );
  }
  return <VitalsPlot points={points} series={spec.series} axis={spec.axis} phone={phone} />;
}

function DesktopChart({ spec, points, head }: { spec: ChartSpec; points: VitalsPoint[]; head: string }) {
  const showLegend = spec.series.length > 1 && !spec.empty;
  return (
    <Card className="flex min-w-0 flex-col">
      <div className="mb-3 flex h-5 items-center justify-between gap-4">
        <h3 className="heading-14 truncate text-gray-1000">{spec.title}</h3>
        {showLegend ? (
          <NetworkLegend spec={spec} latest={points[points.length - 1]} />
        ) : (
          <span className="label-14 tabular-nums text-gray-1000">{head}</span>
        )}
      </div>
      {/* Absolute, so the plot takes the height of the grid row and never sets it. */}
      <div className="relative min-h-0 flex-1">
        <div className="absolute inset-0">
          <PlotArea spec={spec} points={points} phone={false} />
        </div>
      </div>
    </Card>
  );
}

function PhoneChart({ spec, points, reading, isLoading }: {
  spec: ChartSpec;
  points: VitalsPoint[];
  reading: Reading;
  isLoading: boolean;
}) {
  // Without a job the text stands in place of the plot, not twice.
  const caption = spec.empty ? undefined : reading.phoneCaption;
  return (
    <Card className="flex flex-col gap-3 p-4 md:p-4">
      <div className="flex min-w-0 flex-col gap-1">
        <h3 className="label-14 text-gray-900">{spec.phoneTitle}</h3>
        {isLoading ? (
          <Skeleton className="h-8 w-24" />
        ) : (
          <div className="flex items-baseline gap-1 tabular-nums">
            <span className="heading-24 text-gray-1000">{reading.value}</span>
            {reading.phoneUnit && <span className="label-14 text-gray-900">{reading.phoneUnit}</span>}
          </div>
        )}
        {caption && <p className="label-12 truncate text-gray-900">{caption}</p>}
      </div>
      <div className="h-32">
        <PlotArea spec={spec} points={points} phone />
      </div>
    </Card>
  );
}

export function VitalsCharts(props: VitalsChartsProps) {
  const { samples, readings, totalMemoryBytes, hasActiveJob, isUnauthorized, isPhone, isLoading } = props;
  const points = useMemo(() => toPoints(samples), [samples]);
  const memTotal = totalMemoryBytes || samples.find((s) => s.host_mem_total > 0)?.host_mem_total || 0;
  const specs = chartSpecs({ points, memTotal, hasActiveJob, isUnauthorized }, isPhone);

  if (isPhone) {
    return (
      <>
        {specs.map((spec) => (
          <PhoneChart key={spec.id} spec={spec} points={points} reading={readings[spec.id]} isLoading={isLoading} />
        ))}
      </>
    );
  }
  return (
    <div className="grid flex-1 auto-rows-[minmax(200px,1fr)] grid-cols-1 gap-x-4 gap-y-6 lg:grid-cols-2">
      {specs.map((spec) => (
        // A job that is not running has no value, whatever the last sample said.
        <DesktopChart key={spec.id} spec={spec} points={points} head={spec.empty ? '--' : readings[spec.id].head} />
      ))}
    </div>
  );
}
