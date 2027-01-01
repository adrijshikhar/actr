import { Moon, Sun, Monitor, Sparkles, Rows3, Rows4 } from 'lucide-react';
import { cn } from '@/lib/utils';
import { useTheme, type ThemePreference, type DensityMode } from '@/lib/theme';

const THEME_OPTIONS: Array<{
  value: ThemePreference;
  label: string;
  icon: typeof Moon;
}> = [
  { value: 'graphite', label: 'Graphite', icon: Moon },
  { value: 'midnight', label: 'Midnight', icon: Sparkles },
  { value: 'porcelain', label: 'Porcelain', icon: Sun },
  { value: 'system', label: 'System', icon: Monitor },
];

const DENSITY_OPTIONS: Array<{
  value: DensityMode;
  label: string;
  icon: typeof Rows3;
}> = [
  { value: 'standard', label: 'Standard', icon: Rows3 },
  { value: 'compact', label: 'Compact', icon: Rows4 },
];

export interface ThemeSwitcherProps {
  compact?: boolean;
  showDensity?: boolean;
  className?: string;
}

export function ThemeSwitcher({
  compact = false,
  showDensity = true,
  className,
}: ThemeSwitcherProps) {
  const { theme, setTheme, density, setDensity } = useTheme();

  if (compact) {
    return (
      <div className={cn('flex items-center gap-1.5', className)}>
        <label className="sr-only" htmlFor="actr-theme-select">
          Theme
        </label>
        <select
          id="actr-theme-select"
          value={theme}
          onChange={(e) => setTheme(e.target.value as ThemePreference)}
          aria-label="Theme"
          className="h-[var(--control-height)] rounded-geist border border-input bg-surface-1 px-2 text-[12px] font-medium text-foreground cursor-pointer"
        >
          {THEME_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>

        {showDensity && (
          <button
            type="button"
            onClick={() => setDensity(density === 'standard' ? 'compact' : 'standard')}
            aria-label={`Density: ${density}. Toggle density`}
            title={`Density: ${density}`}
            className="inline-flex h-[var(--control-height)] items-center gap-1 rounded-geist border border-input bg-surface-1 px-2 text-[12px] font-medium text-foreground-secondary hover:text-foreground hover:bg-surface-2 cursor-pointer"
          >
            {density === 'compact' ? (
              <Rows4 className="w-3.5 h-3.5" />
            ) : (
              <Rows3 className="w-3.5 h-3.5" />
            )}
            <span className="hidden sm:inline capitalize">{density}</span>
          </button>
        )}
      </div>
    );
  }

  return (
    <div className={cn('flex flex-wrap items-center gap-2', className)}>
      <div
        role="group"
        aria-label="Color theme"
        className="inline-flex items-center rounded-geist border border-input bg-surface-1 p-0.5"
      >
        {THEME_OPTIONS.map((opt) => {
          const Icon = opt.icon;
          const active = theme === opt.value;
          return (
            <button
              key={opt.value}
              type="button"
              aria-pressed={active}
              onClick={() => setTheme(opt.value)}
              className={cn(
                'inline-flex items-center gap-1 rounded-[4px] px-2 py-1 text-[12px] font-medium transition-colors cursor-pointer',
                active
                  ? 'bg-selection text-accent-foreground'
                  : 'text-foreground-secondary hover:text-foreground hover:bg-surface-2'
              )}
            >
              <Icon className="w-3.5 h-3.5" />
              <span>{opt.label}</span>
            </button>
          );
        })}
      </div>

      {showDensity && (
        <div
          role="group"
          aria-label="Display density"
          className="inline-flex items-center rounded-geist border border-input bg-surface-1 p-0.5"
        >
          {DENSITY_OPTIONS.map((opt) => {
            const Icon = opt.icon;
            const active = density === opt.value;
            return (
              <button
                key={opt.value}
                type="button"
                aria-pressed={active}
                onClick={() => setDensity(opt.value)}
                className={cn(
                  'inline-flex items-center gap-1 rounded-[4px] px-2 py-1 text-[12px] font-medium transition-colors cursor-pointer',
                  active
                    ? 'bg-selection text-accent-foreground'
                    : 'text-foreground-secondary hover:text-foreground hover:bg-surface-2'
                )}
              >
                <Icon className="w-3.5 h-3.5" />
                <span>{opt.label}</span>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
