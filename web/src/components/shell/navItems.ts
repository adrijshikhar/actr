import { History, Server } from 'lucide-react';
import { Activity } from '@/components/animate-ui/icons/activity';
import { KeyRound } from '@/components/animate-ui/icons/key-round';
import { LayoutDashboard } from '@/components/animate-ui/icons/layout-dashboard';
import type { NavTab } from '@/context/AppContext';

export const NAV_ITEMS = [
  { tab: 'dashboard', label: 'Dashboard', icon: LayoutDashboard },
  { tab: 'vitals', label: 'Host vitals', icon: Activity },
  { tab: 'runners', label: 'Runners', icon: Server },
  { tab: 'history', label: 'History', icon: History },
  { tab: 'secrets', label: 'Secrets', icon: KeyRound },
] as const;

/** The nav entry that stays active on screens without one of their own. */
export function activeSection(tab: NavTab): NavTab {
  if (tab === 'run-detail') return 'history';
  if (tab === 'runner-log') return 'runners';
  return tab;
}
