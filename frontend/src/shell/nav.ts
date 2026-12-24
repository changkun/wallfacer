// The pages of the console: one source for the rail, the crumb in the top bar,
// the window's title and the search, so a page has one name everywhere.
import type { IconName } from '../ui/icons';
import { BOARD } from '../lib/links';

export interface NavItem {
  id: string;
  label: string;
  to: string;
  icon: IconName;
}

export interface NavGroup {
  label?: string;
  pin?: 'bottom';
  items: NavItem[];
}

export const NAV_GROUPS: NavGroup[] = [
  {
    label: 'Workspace',
    items: [
      { id: 'chat', label: 'Chat', to: '/chat', icon: 'chat' },
      { id: 'plan', label: 'Plan', to: '/plan', icon: 'plan' },
      { id: 'whiteboard', label: 'Whiteboard', to: '/whiteboard', icon: 'whiteboard' },
      { id: 'artifacts', label: 'Artifacts', to: '/artifacts', icon: 'artifacts' },
      { id: 'board', label: 'Board', to: BOARD, icon: 'board' },
      { id: 'agent-graph', label: 'Agents', to: '/agent-graph', icon: 'graph' },
      { id: 'routines', label: 'Routines', to: '/routines', icon: 'routines' },
      { id: 'mission', label: 'Mission Control', to: '/mission', icon: 'mission' },
      { id: 'analytics', label: 'Analytics', to: '/analytics', icon: 'analytics' },
    ],
  },
  {
    pin: 'bottom',
    items: [
      { id: 'docs', label: 'Docs', to: '/docs', icon: 'docs' },
      { id: 'settings', label: 'Settings', to: '/settings', icon: 'settings' },
    ],
  },
];

/** The page an address belongs to; a page of the docs belongs to Docs. */
export function pageOf(path: string): NavItem | undefined {
  return NAV_GROUPS.flatMap((g) => g.items).find((i) => path === i.to || path.startsWith(`${i.to}/`));
}
