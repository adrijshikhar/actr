import { useState, useEffect } from 'react';
import {
  Activity,
  Cpu,
  HardDrive,
  Network,
  Server,
  RefreshCw,
  LayoutGrid,
  Rows,
  Clock,
  Pause,
  Play,
} from 'lucide-react';
import { fetchRunners, ApiError, type StatusResponse, type RunnerInfo } from '@/lib/api';
import {
  useHostVitalsStream,
  TIME_WINDOWS,
  REFRESH_INTERVALS,
} from '@/hooks/useHostVitalsStream';
import {
  formatBytes,
  formatDuration,
  formatRate,
  formatAppVersion,
  getProgressWidthClass,
  cn,
} from '@/lib/utils';
import {
  CpuAreaChart,
  MemoryAreaChart,
  DiskAreaChart,
  NetworkAreaChart,
} from '@/components/charts';
import { Badge } from '@/components/ui/badge';
import { StateBanner } from '@/components/ui/StateBanner';

export interface HostVitalsViewProps {
  status?: StatusResponse | null;
  onRefresh?: () => Promise<void> | void;
  onAuthRequired?: () => void;
}

export function HostVitalsView({
  status,
  onRefresh,
  onAuthRequired,
}: HostVitalsViewProps) {
  const [layoutMode, setLayoutMode] = useState<'grid' | 'stacked'>('grid');
  const [runners, setRunners] = useState<RunnerInfo[]>([]);

  const {
    metricsHistory,
    streamActive,
    lastTick,
    sampleCount,
    timeWindow,
    setTimeWindow,
    refreshCadence,
    isPaused,
    isPolling,
    historyError,
    dataSource,
    cpuUnavailableReason,
    togglePause,
    handleCadenceChange,
    handleManualPoll,
  } = useHostVitalsStream({
    status,
    onRefreshStatus: onRefresh,
    onAuthRequired,
  });

  useEffect(() => {
    const controller = new AbortController();
    fetchRunners(controller.signal)
      .then((data) => {
        if (!controller.signal.aborted) {
          setRunners(data || []);
        }
      })
      .catch((err: unknown) => {
        if (controller.signal.aborted) return;
        if (err instanceof ApiError && err.status === 401) {
          onAuthRequired?.();
        }
      });
    return () => controller.abort();
  }, [onAuthRequired]);

  const latest = metricsHistory[metricsHistory.length - 1];
  const currentCpu = latest?.host_cpu ?? (status?.host_cpu || 0);
  const currentMemUsed = latest?.host_mem_used ?? (status?.host_mem_used || 0);
  const currentMemTotal = latest?.host_mem_total ?? (status?.host_mem_total || 1);
  const memPercent = Math.min(Math.round((currentMemUsed / Math.max(currentMemTotal, 1)) * 100), 100);

  const diskWriteRate = latest?.disk_write_rate || 0;
  const netRxRate = latest?.net_rx_rate || 0;
  const netTxRate = latest?.net_tx_rate || 0;
  const totalIoRate = netRxRate + netTxRate;

  const totalActiveSlots = runners.reduce((acc, r) => acc + (r.active_slots || 0), 0);
  const totalMaxSlots =
    runners.reduce((acc, r) => acc + (r.max_concurrency || 0), 0) ||
    Math.max(status?.total_runners || 1, 1);

  const connected = Boolean(status?.daemon_connected);
  const versionDisplay = status?.version
    ? formatAppVersion(status.version).display
    : '—';

  const activeWindowLabel =
    TIME_WINDOWS.find((w) => w.value === timeWindow)?.label || `${timeWindow}s`;
  const activeCadenceLabel =
    REFRESH_INTERVALS.find((r) => r.value === refreshCadence)?.label || refreshCadence;

  return (
    <div className="space-y-6">
      {historyError && (
        <StateBanner
          variant="warn"
          title="Historical metrics unavailable"
          message={historyError}
        />
      )}

      {/* View Header & Stream State Bar */}
      <div className="p-3 sm:p-4 rounded-geist bg-surface-1 border border-border">
        <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-3">
          {/* Left: Identity, Stream Status & Buffer Info */}
          <div className="space-y-1 min-w-0">
            <div className="flex flex-wrap items-center gap-2 min-w-0">
              <Activity className="w-4 h-4 text-accent-foreground flex-shrink-0" />
              <h2 className="text-[14px] font-semibold text-foreground tracking-tight">
                Host Node Telemetry
              </h2>
              <Badge
                variant={isPaused ? 'warn' : streamActive ? 'ok' : 'neutral'}
                className="font-sans text-[11px]"
              >
                <span
                  className={cn(
                    'w-1.5 h-1.5 rounded-full flex-shrink-0',
                    isPaused
                      ? 'bg-status-warn'
                      : streamActive
                      ? 'bg-status-ok animate-pulse'
                      : 'bg-muted-foreground'
                  )}
                />
                <span>
                  {isPaused
                    ? 'Paused'
                    : streamActive
                    ? `${activeCadenceLabel} Stream`
                    : 'Connecting'}
                </span>
              </Badge>
            </div>

            <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] font-mono tabular-nums text-muted-foreground">
              <span className="font-sans text-foreground-secondary">
                Continuous kernel I/O & hardware telemetry
              </span>
              <span aria-hidden="true">·</span>
              <span>
                Window: <span className="text-foreground font-medium">{activeWindowLabel}</span>
              </span>
              <span aria-hidden="true">·</span>
              <span>
                Buffer: <span className="text-foreground font-medium">{sampleCount} samples</span>
              </span>
              {lastTick && (
                <>
                  <span aria-hidden="true">·</span>
                  <span>
                    Last: <span className="text-foreground font-medium">{lastTick}</span>
                  </span>
                </>
              )}
            </div>
          </div>

          {/* Right: Responsive Wrapping Toolbar (zero overflow at 390px) */}
          <div className="flex flex-wrap items-center gap-2 text-[12px] font-sans flex-shrink-0">
            {/* Time Window Select */}
            <div className="flex items-center gap-1.5 h-[var(--control-height)] bg-surface-2 border border-input rounded-geist px-2.5 text-foreground-secondary">
              <Clock className="w-3.5 h-3.5 text-muted-foreground flex-shrink-0" />
              <label htmlFor="time-window-select" className="sr-only">
                Time Window Range
              </label>
              <select
                id="time-window-select"
                value={timeWindow}
                onChange={(e) => setTimeWindow(Number(e.target.value))}
                className="bg-transparent text-foreground font-medium text-[12px] focus:outline-none cursor-pointer"
                title="Select rolling time window"
              >
                {TIME_WINDOWS.map((w) => (
                  <option
                    key={w.value}
                    value={w.value}
                    className="bg-surface-1 text-foreground"
                  >
                    {w.label}
                  </option>
                ))}
              </select>
            </div>

            {/* Stream Pause/Play + Cadence + Instant Poll */}
            <div className="flex items-center h-[var(--control-height)] border border-input rounded-geist bg-surface-2 overflow-hidden">
              <button
                type="button"
                onClick={togglePause}
                aria-label={isPaused ? 'Resume live metrics stream' : 'Pause metrics stream'}
                className={cn(
                  'flex items-center justify-center h-full px-2.5 border-r border-border transition-colors cursor-pointer select-none',
                  isPaused
                    ? 'bg-status-warn-bg text-status-warn'
                    : 'text-foreground-secondary hover:text-foreground hover:bg-surface-3'
                )}
                title={
                  isPaused
                    ? 'Resume live stream'
                    : 'Pause graph updates to inspect points'
                }
              >
                {isPaused ? (
                  <Play className="w-3.5 h-3.5 fill-current" />
                ) : (
                  <Pause className="w-3.5 h-3.5" />
                )}
              </button>

              <div className="flex items-center px-2 h-full">
                <label htmlFor="refresh-cadence-select" className="sr-only">
                  Auto-Refresh Cadence
                </label>
                <select
                  id="refresh-cadence-select"
                  value={refreshCadence}
                  onChange={(e) => handleCadenceChange(e.target.value)}
                  className={cn(
                    'bg-transparent font-medium text-[12px] focus:outline-none cursor-pointer',
                    isPaused ? 'text-status-warn font-semibold' : 'text-foreground'
                  )}
                  title="Select auto-refresh interval"
                >
                  {REFRESH_INTERVALS.map((r) => (
                    <option
                      key={r.value}
                      value={r.value}
                      className="bg-surface-1 text-foreground"
                    >
                      {r.label}
                    </option>
                  ))}
                </select>
              </div>

              <button
                type="button"
                onClick={handleManualPoll}
                disabled={isPolling}
                className="flex items-center justify-center h-full px-2.5 border-l border-border text-foreground-secondary hover:text-foreground hover:bg-surface-3 transition-colors cursor-pointer disabled:opacity-50"
                title="Fetch instantaneous telemetry snapshot"
                aria-label="Poll metrics snapshot"
              >
                <RefreshCw
                  className={cn(
                    'w-3.5 h-3.5',
                    isPolling && 'animate-spin text-accent-foreground'
                  )}
                />
              </button>
            </div>

            {/* Layout Mode Switcher */}
            <div className="flex items-center h-[var(--control-height)] border border-input rounded-geist bg-surface-2 p-0.5">
              <button
                type="button"
                onClick={() => setLayoutMode('grid')}
                className={cn(
                  'p-1.5 rounded-[4px] transition-colors cursor-pointer',
                  layoutMode === 'grid'
                    ? 'bg-selection text-accent-foreground'
                    : 'text-muted-foreground hover:text-foreground'
                )}
                title="2x2 Grid View"
                aria-label="2x2 Grid View"
                aria-pressed={layoutMode === 'grid'}
              >
                <LayoutGrid className="w-3.5 h-3.5" />
              </button>
              <button
                type="button"
                onClick={() => setLayoutMode('stacked')}
                className={cn(
                  'p-1.5 rounded-[4px] transition-colors cursor-pointer',
                  layoutMode === 'stacked'
                    ? 'bg-selection text-accent-foreground'
                    : 'text-muted-foreground hover:text-foreground'
                )}
                title="Stacked View"
                aria-label="Stacked View"
                aria-pressed={layoutMode === 'stacked'}
              >
                <Rows className="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>
      </div>

      {/* Top 4 Vitals Gauges */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
        {/* Host CPU Card */}
        <div className="rounded-geist bg-surface-1 border border-border p-3.5 flex flex-col justify-between">
          <div className="flex items-center justify-between text-[12px] text-foreground-secondary pb-1.5 border-b border-border">
            <span className="font-semibold text-foreground">CPU Utilization</span>
            <Cpu className="w-3.5 h-3.5 text-chart-cpu" />
          </div>
          <div className="my-2">
            {cpuUnavailableReason ? (
              <>
                <div className="text-[14px] font-semibold text-status-warn">
                  {cpuUnavailableReason}
                </div>
                <p className="text-[11px] text-muted-foreground mt-0.5">
                  Kernel CPU stats unavailable without root
                </p>
              </>
            ) : (
              <>
                <div className="text-[24px] leading-7 font-bold font-mono tabular-nums tracking-tight text-foreground">
                  {currentCpu.toFixed(1)}%
                </div>
                <p className="text-[11px] font-mono tabular-nums text-foreground-secondary">
                  Load 1m: {latest?.host_load_1m ? latest.host_load_1m.toFixed(2) : '0.00'}
                </p>
              </>
            )}
          </div>
          <div className="space-y-1 pt-1.5 border-t border-border">
            <div className="w-full bg-surface-2 h-1.5 rounded-full overflow-hidden border border-border">
              <div
                className={cn(
                  'bg-chart-cpu h-full transition-all duration-300 rounded-full',
                  getProgressWidthClass(cpuUnavailableReason ? 0 : currentCpu)
                )}
              />
            </div>
            <div className="flex items-center justify-between text-[10px] font-mono tabular-nums text-muted-foreground">
              <span>
                Idle:{' '}
                {cpuUnavailableReason
                  ? '—'
                  : `${Math.max(100 - currentCpu, 0).toFixed(1)}%`}
              </span>
              <span>
                Active: {cpuUnavailableReason ? '—' : `${currentCpu.toFixed(1)}%`}
              </span>
            </div>
          </div>
        </div>

        {/* Host Memory Card */}
        <div className="rounded-geist bg-surface-1 border border-border p-3.5 flex flex-col justify-between">
          <div className="flex items-center justify-between text-[12px] text-foreground-secondary pb-1.5 border-b border-border">
            <span className="font-semibold text-foreground">Host Memory</span>
            <HardDrive className="w-3.5 h-3.5 text-chart-mem" />
          </div>
          <div className="my-2">
            <div className="text-[24px] leading-7 font-bold font-mono tabular-nums tracking-tight text-foreground">
              {formatBytes(currentMemUsed)}
            </div>
            <p className="text-[11px] font-mono tabular-nums text-foreground-secondary">
              of {formatBytes(currentMemTotal)} ({memPercent}%)
            </p>
          </div>
          <div className="space-y-1 pt-1.5 border-t border-border">
            <div className="w-full bg-surface-2 h-1.5 rounded-full overflow-hidden border border-border">
              <div
                className={cn(
                  'bg-chart-mem h-full transition-all duration-300 rounded-full',
                  getProgressWidthClass(memPercent)
                )}
              />
            </div>
            <div className="flex items-center justify-between text-[10px] font-mono tabular-nums text-muted-foreground">
              <span>{memPercent}% used</span>
              <span>{formatBytes(Math.max(currentMemTotal - currentMemUsed, 0))} free</span>
            </div>
          </div>
        </div>

        {/* Disk Write Activity */}
        <div className="rounded-geist bg-surface-1 border border-border p-3.5 flex flex-col justify-between">
          <div className="flex items-center justify-between text-[12px] text-foreground-secondary pb-1.5 border-b border-border">
            <span className="font-semibold text-foreground">Disk Write I/O</span>
            <HardDrive className="w-3.5 h-3.5 text-chart-disk" />
          </div>
          <div className="my-2">
            <div className="text-[24px] leading-7 font-bold font-mono tabular-nums tracking-tight text-foreground">
              {formatRate(diskWriteRate)}
            </div>
            <p className="text-[11px] font-mono tabular-nums text-foreground-secondary">
              Used: {formatBytes(latest?.disk_used_bytes || 0)}
            </p>
          </div>
          <div className="pt-1.5 border-t border-border flex items-center justify-between text-[10px] font-mono tabular-nums text-muted-foreground">
            <span>Storage: {formatBytes(latest?.disk_used_bytes || 0)}</span>
            <span>Ratio: {Math.round((latest?.disk_used_ratio || 0) * 100)}%</span>
          </div>
        </div>

        {/* Network Transfer */}
        <div className="rounded-geist bg-surface-1 border border-border p-3.5 flex flex-col justify-between">
          <div className="flex items-center justify-between text-[12px] text-foreground-secondary pb-1.5 border-b border-border">
            <span className="font-semibold text-foreground">Network Bandwidth</span>
            <Network className="w-3.5 h-3.5 text-chart-net" />
          </div>
          <div className="my-2">
            <div className="text-[24px] leading-7 font-bold font-mono tabular-nums tracking-tight text-foreground">
              {formatRate(totalIoRate)}
            </div>
            <p className="text-[11px] font-mono tabular-nums text-foreground-secondary">
              RX {formatRate(netRxRate)} · TX {formatRate(netTxRate)}
            </p>
          </div>
          <div className="pt-1.5 border-t border-border flex items-center justify-between text-[10px] font-mono tabular-nums text-muted-foreground">
            <span>Sockets: Active</span>
            <span>Cadence: 1.0 Hz</span>
          </div>
        </div>
      </div>

      {/* 4 Dedicated Telemetry Area Charts */}
      <div
        className={cn(
          layoutMode === 'grid' ? 'grid grid-cols-1 xl:grid-cols-2 gap-4' : 'space-y-4'
        )}
      >
        <CpuAreaChart
          data={metricsHistory}
          height={layoutMode === 'grid' ? 200 : 240}
          title="CPU Utilization"
          description="Physical core execution load over time"
          showCard={true}
          dataSource={dataSource}
          unavailableReason={cpuUnavailableReason}
        />

        <MemoryAreaChart
          data={metricsHistory}
          height={layoutMode === 'grid' ? 200 : 240}
          totalMemoryBytes={status?.host_mem_total}
          title="Memory Allocation"
          description="Physical RAM resident set size and host allocation"
          showCard={true}
          dataSource={dataSource}
        />

        <DiskAreaChart
          data={metricsHistory}
          height={layoutMode === 'grid' ? 200 : 240}
          title="Disk Write Activity"
          description="Real-time storage controller commit rate"
          showCard={true}
          dataSource={dataSource}
        />

        <NetworkAreaChart
          data={metricsHistory}
          height={layoutMode === 'grid' ? 200 : 240}
          title="Network Bandwidth"
          description="Socket throughput (RX / TX)"
          showCard={true}
          dataSource={dataSource}
        />
      </div>

      {/* Node System Details / Specifications */}
      <div className="rounded-geist bg-surface-1 border border-border overflow-hidden">
        <div className="px-4 py-3 border-b border-border flex items-center justify-between">
          <div className="flex items-center gap-2">
            <Server className="w-4 h-4 text-muted-foreground" />
            <h3 className="text-[13px] font-semibold text-foreground tracking-tight">
              Host Node Specification & Daemon Diagnostics
            </h3>
          </div>
          <Badge variant="neutral" className="font-mono text-[11px]">
            {versionDisplay}
          </Badge>
        </div>

        <div className="grid grid-cols-2 md:grid-cols-4 divide-y md:divide-y-0 md:divide-x divide-border text-[12px] font-mono tabular-nums">
          <div className="p-4 space-y-1">
            <span className="text-[11px] text-muted-foreground uppercase tracking-wider block font-sans">
              Daemon Status
            </span>
            <div className="flex items-center gap-1.5">
              <span
                className={cn(
                  'w-2 h-2 rounded-full',
                  connected ? 'bg-status-ok' : 'bg-status-err'
                )}
              />
              <span className="font-semibold text-foreground">
                {connected ? 'Connected' : 'Disconnected'}
              </span>
            </div>
            <span className="text-[11px] text-muted-foreground block">
              PID {latest?.pid || '—'}
            </span>
          </div>

          <div className="p-4 space-y-1">
            <span className="text-[11px] text-muted-foreground uppercase tracking-wider block font-sans">
              Daemon Uptime
            </span>
            <span className="font-semibold text-foreground block">
              {formatDuration(status?.uptime_seconds || 0)}
            </span>
            <span className="text-[11px] text-muted-foreground block">
              {connected ? 'Orchestrator active' : 'Daemon offline'}
            </span>
          </div>

          <div className="p-4 space-y-1">
            <span className="text-[11px] text-muted-foreground uppercase tracking-wider block font-sans">
              Cluster Slots
            </span>
            <span className="font-semibold text-foreground block">
              {totalActiveSlots} of {totalMaxSlots} slots occupied
            </span>
            <span className="text-[11px] text-muted-foreground block">
              {runners.length} runner{runners.length === 1 ? '' : 's'} registered
            </span>
          </div>

          <div className="p-4 space-y-1">
            <span className="text-[11px] text-muted-foreground uppercase tracking-wider block font-sans">
              Telemetry Stream
            </span>
            <span
              className={cn(
                'font-semibold block',
                streamActive ? 'text-status-ok' : 'text-foreground-secondary'
              )}
            >
              /api/metrics/stream
            </span>
            <span className="text-[11px] text-muted-foreground block">
              Cadence {isPaused ? 'Paused' : activeCadenceLabel} · Window {activeWindowLabel}
            </span>
          </div>
        </div>
      </div>
    </div>
  );
}
