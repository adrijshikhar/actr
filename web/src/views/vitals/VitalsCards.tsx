import { Cpu, HardDrive, MemoryStick, Network, type LucideIcon } from 'lucide-react';
import { MetricCard } from '@/components/ui/card';
import type { Reading, Readings } from './vitalsReadings';

const CARDS: Array<{ key: keyof Readings; title: string; icon: LucideIcon; tone?: 'accent' | 'ok' }> = [
  { key: 'cpu', title: 'Host CPU', icon: Cpu, tone: 'accent' },
  { key: 'memory', title: 'Host memory', icon: MemoryStick, tone: 'ok' },
  { key: 'disk', title: 'Disk write', icon: HardDrive },
  { key: 'network', title: 'Network', icon: Network },
];

function progressOf(reading: Reading, tone?: 'accent' | 'ok') {
  return tone && reading.percent !== undefined ? { percent: reading.percent, tone } : undefined;
}

export function VitalsCards({ readings, isLoading }: { readings: Readings; isLoading: boolean }) {
  return (
    <div className="grid grid-cols-2 gap-4 xl:grid-cols-4">
      {CARDS.map(({ key, title, icon: Icon, tone }) => (
        <MetricCard
          key={key}
          title={title}
          className="h-[168px] min-h-0"
          loading={isLoading}
          icon={<Icon size={16} strokeWidth={1.5} aria-hidden="true" />}
          figure={readings[key].value}
          unit={readings[key].unit}
          caption={readings[key].caption}
          progress={progressOf(readings[key], tone)}
        />
      ))}
    </div>
  );
}
