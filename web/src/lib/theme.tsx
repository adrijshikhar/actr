import React, { createContext, useContext, useEffect, useState, useCallback, useMemo } from 'react';

export type ThemePreference = 'graphite' | 'midnight' | 'porcelain' | 'system';
export type ResolvedTheme = 'graphite' | 'midnight' | 'porcelain';
export type DensityMode = 'standard' | 'compact';

const THEME_STORAGE_KEY = 'actr-theme';
const DENSITY_STORAGE_KEY = 'actr-density';

export interface ThemeColors {
  bg: string;
  surface1: string;
  surface2: string;
  surface3: string;
  border: string;
  borderStrong: string;
  input: string;
  foreground: string;
  foregroundSecondary: string;
  mutedForeground: string;
  accentBrand: string;
  accentFill: string;
  accentForeground: string;
  accentOnFill: string;
  selection: string;
  ring: string;
  statusOk: string;
  statusOkBg: string;
  statusWarn: string;
  statusWarnBg: string;
  statusErr: string;
  statusErrBg: string;
  statusErrFill: string;
  chartCpu: string;
  chartMem: string;
  chartDisk: string;
  chartNet: string;
  chartAxis: string;
}

function getSystemTheme(): ResolvedTheme {
  if (typeof window === 'undefined' || !window.matchMedia) {
    return 'graphite';
  }
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'graphite' : 'porcelain';
}

function readStoredTheme(): ThemePreference {
  try {
    const val = localStorage.getItem(THEME_STORAGE_KEY);
    if (val === 'graphite' || val === 'midnight' || val === 'porcelain' || val === 'system') {
      return val;
    }
  } catch {
    // Restricted storage
  }
  return 'graphite';
}

function readStoredDensity(): DensityMode {
  try {
    const val = localStorage.getItem(DENSITY_STORAGE_KEY);
    if (val === 'standard' || val === 'compact') {
      return val;
    }
  } catch {
    // Restricted storage
  }
  return 'standard';
}

function applyThemeToDom(resolved: ResolvedTheme, density: DensityMode) {
  if (typeof document === 'undefined') return;
  const root = document.documentElement;
  const isDark = resolved === 'graphite' || resolved === 'midnight';
  root.setAttribute('data-theme', resolved);
  root.setAttribute('data-density', density);
  root.classList.toggle('dark', isDark);
  root.style.colorScheme = isDark ? 'dark' : 'light';
}

/**
 * Reads computed CSS custom property values from document.documentElement
 * so Recharts/SVG elements adapt to Graphite, Midnight, and Porcelain without hardcoded hexes.
 */
export function readThemeColors(): ThemeColors {
  if (typeof document === 'undefined' || typeof getComputedStyle === 'undefined') {
    return {
      bg: '',
      surface1: '',
      surface2: '',
      surface3: '',
      border: '',
      borderStrong: '',
      input: '',
      foreground: '',
      foregroundSecondary: '',
      mutedForeground: '',
      accentBrand: '',
      accentFill: '',
      accentForeground: '',
      accentOnFill: '',
      selection: '',
      ring: '',
      statusOk: '',
      statusOkBg: '',
      statusWarn: '',
      statusWarnBg: '',
      statusErr: '',
      statusErrBg: '',
      statusErrFill: '',
      chartCpu: '',
      chartMem: '',
      chartDisk: '',
      chartNet: '',
      chartAxis: '',
    };
  }
  const style = getComputedStyle(document.documentElement);
  const get = (name: string) => style.getPropertyValue(name).trim();

  return {
    bg: get('--bg'),
    surface1: get('--surface-1'),
    surface2: get('--surface-2'),
    surface3: get('--surface-3'),
    border: get('--border'),
    borderStrong: get('--border-strong'),
    input: get('--input'),
    foreground: get('--foreground'),
    foregroundSecondary: get('--foreground-secondary'),
    mutedForeground: get('--muted-foreground'),
    accentBrand: get('--accent-brand'),
    accentFill: get('--accent-fill'),
    accentForeground: get('--accent-foreground'),
    accentOnFill: get('--accent-on-fill'),
    selection: get('--selection'),
    ring: get('--ring'),
    statusOk: get('--status-ok'),
    statusOkBg: get('--status-ok-bg'),
    statusWarn: get('--status-warn'),
    statusWarnBg: get('--status-warn-bg'),
    statusErr: get('--status-err'),
    statusErrBg: get('--status-err-bg'),
    statusErrFill: get('--status-err-fill'),
    chartCpu: get('--chart-cpu'),
    chartMem: get('--chart-mem'),
    chartDisk: get('--chart-disk'),
    chartNet: get('--chart-net'),
    chartAxis: get('--chart-axis'),
  };
}

interface ThemeContextValue {
  theme: ThemePreference;
  resolvedTheme: ResolvedTheme;
  density: DensityMode;
  setTheme: (next: ThemePreference) => void;
  setDensity: (next: DensityMode) => void;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

export function ThemeProvider({ children }: { children: React.ReactNode }) {
  const [theme, setThemeState] = useState<ThemePreference>(readStoredTheme);
  const [systemTheme, setSystemTheme] = useState<ResolvedTheme>(getSystemTheme);
  const [density, setDensityState] = useState<DensityMode>(readStoredDensity);

  const resolvedTheme: ResolvedTheme = theme === 'system' ? systemTheme : theme;

  useEffect(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return;
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const onChange = (e: MediaQueryListEvent) => {
      setSystemTheme(e.matches ? 'graphite' : 'porcelain');
    };
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  useEffect(() => {
    applyThemeToDom(resolvedTheme, density);
  }, [resolvedTheme, density]);

  const setTheme = useCallback((next: ThemePreference) => {
    setThemeState(next);
    try {
      localStorage.setItem(THEME_STORAGE_KEY, next);
    } catch {
      // Restricted storage
    }
  }, []);

  const setDensity = useCallback((next: DensityMode) => {
    setDensityState(next);
    try {
      localStorage.setItem(DENSITY_STORAGE_KEY, next);
    } catch {
      // Restricted storage
    }
  }, []);

  const value = useMemo<ThemeContextValue>(
    () => ({
      theme,
      resolvedTheme,
      density,
      setTheme,
      setDensity,
    }),
    [theme, resolvedTheme, density, setTheme, setDensity]
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) {
    throw new Error('useTheme must be used within a ThemeProvider');
  }
  return ctx;
}
