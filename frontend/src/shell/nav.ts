// The pages of the console: one source for the rail, the crumb in the top bar,
// the window's title and the search, so a page has one name everywhere.
import type { RouteLocation } from 'vue-router';
import type { IconName } from '../ui/icons';
import { BOARD, NOTES, SHIPPING } from '../lib/links';

export interface NavItem {
  id: string;
  label: string;
  to: string;
  icon: IconName;
}

/** At the top of the rail, below the search. */
export const TOP_PAGES: NavItem[] = [
  { id: 'artifacts', label: 'Artifacts', to: '/artifacts', icon: 'artifacts' },
  { id: 'schedule', label: 'Schedule', to: '/schedule', icon: 'calendar' },
];

/** The group below it. */
export const WORK_PAGES: NavItem[] = [
  { id: 'chat', label: 'Chat', to: '/chat', icon: 'chat' },
  { id: 'plan', label: 'Plan', to: '/plan', icon: 'plan' },
  { id: 'notes', label: 'Notes', to: NOTES, icon: 'notes' },
  { id: 'shipping', label: 'Shipping', to: SHIPPING, icon: 'shipping' },
  { id: 'whiteboard', label: 'Whiteboard', to: '/whiteboard', icon: 'whiteboard' },
  { id: 'board', label: 'Board', to: BOARD, icon: 'board' },
  { id: 'agent-graph', label: 'Agents', to: '/agent-graph', icon: 'graph' },
  { id: 'mission', label: 'Mission Control', to: '/mission', icon: 'mission' },
];

/** In the menu at the foot of the rail. */
export const MENU_PAGES: NavItem[] = [
  { id: 'settings', label: 'Settings', to: '/settings', icon: 'settings' },
  { id: 'analytics', label: 'Analytics', to: '/settings?tab=analytics', icon: 'analytics' },
  { id: 'docs', label: 'Docs', to: '/docs', icon: 'docs' },
];

export const PAGES: NavItem[] = [...TOP_PAGES, ...WORK_PAGES, ...MENU_PAGES];

/** The pages that show the work of one project or of all. */
const OF_PROJECTS = [BOARD, '/plan', '/chat', NOTES];
export const showsProjects = (path: string) => OF_PROJECTS.includes(path);

/** The page an address belongs to; a page of the docs belongs to Docs, and one of the settings without an entry of its own to Settings. */
export function pageOf({ path, query }: Pick<RouteLocation, 'path' | 'query'>): NavItem | undefined {
  return PAGES.find((i) => i.to === `${path}?tab=${query.tab}`) ?? PAGES.find((i) => path === i.to || path.startsWith(`${i.to}/`));
}
