import * as React from 'react';
import { createPortal } from 'react-dom';

export interface TopBarOptions {
  title?: string;
  /** Second line of the phone top bar. */
  sub?: string;
  onBack?: () => void;
  /** Used only by the phone top bar. */
  onReload?: () => void | Promise<void>;
}

// Two contexts: a view that sets values must not re-render when they change.
const SetterContext = React.createContext<{
  setOptions: (options: TopBarOptions) => void;
  setExtraEl: (el: HTMLElement | null) => void;
  setActionsEl: (el: HTMLElement | null) => void;
} | null>(null);
const ValueContext = React.createContext<{
  options: TopBarOptions;
  extraEl: HTMLElement | null;
  actionsEl: HTMLElement | null;
} | null>(null);

export function TopBarProvider({ children }: { children: React.ReactNode }) {
  const [options, setOptions] = React.useState<TopBarOptions>({});
  const [extraEl, setExtraEl] = React.useState<HTMLElement | null>(null);
  const [actionsEl, setActionsEl] = React.useState<HTMLElement | null>(null);
  const setters = React.useMemo(() => ({ setOptions, setExtraEl, setActionsEl }), []);
  const values = React.useMemo(() => ({ options, extraEl, actionsEl }), [options, extraEl, actionsEl]);
  return (
    <SetterContext.Provider value={setters}>
      <ValueContext.Provider value={values}>{children}</ValueContext.Provider>
    </SetterContext.Provider>
  );
}

/** For the top bars of the shell. */
export function useTopBarSlots() {
  const setters = React.useContext(SetterContext);
  const values = React.useContext(ValueContext);
  if (!setters || !values) throw new Error('useTopBarSlots must be used inside TopBarProvider');
  return { ...setters, ...values };
}

export function useTopBar({ title, sub, onBack, onReload }: TopBarOptions) {
  const setOptions = React.useContext(SetterContext)?.setOptions;
  const latest = React.useRef<TopBarOptions>({});
  latest.current = { onBack, onReload };
  const hasBack = Boolean(onBack);
  const hasReload = Boolean(onReload);

  React.useLayoutEffect(() => {
    setOptions?.({
      title,
      sub,
      onBack: hasBack ? () => latest.current.onBack?.() : undefined,
      onReload: hasReload ? () => latest.current.onReload?.() : undefined,
    });
    return () => setOptions?.({});
  }, [setOptions, title, sub, hasBack, hasReload]);
}

function Slot({ name, children }: { name: 'extraEl' | 'actionsEl'; children: React.ReactNode }) {
  const values = React.useContext(ValueContext);
  // Without a shell (view tests) the content stays where it is.
  if (!values) return <>{children}</>;
  const target = values[name];
  return target ? createPortal(children, target) : null;
}

export function TopBarExtra({ children }: { children: React.ReactNode }) {
  return <Slot name="extraEl">{children}</Slot>;
}

export function TopBarActions({ children }: { children: React.ReactNode }) {
  return <Slot name="actionsEl">{children}</Slot>;
}
