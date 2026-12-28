// The pages of the console: one source for the rail, the crumb in the top bar,
// the window's title and the search, so a page has one name everywhere.
import type { RouteLocation } from 'vue-router';
import type { IconName } from '../ui/icons';
import { BOARD, CHAT, NOTES, PLAN, SHIPPING } from '../lib/links';

export interface NavItem {
  id: string;
  label: string;
  to: string;
  icon: IconName;
}

/** The way of a piece of work, in its order: said, written down, worked on, handed to its users. */
export const WAY_PAGES: NavItem[] = [
  { id: 'chat', label: 'Chat', to: CHAT, icon: 'chat' },
  { id: 'plan', label: 'Plan', to: PLAN, icon: 'plan' },
  { id: 'board', label: 'Board', to: BOARD, icon: 'board' },
  { id: 'shipping', label: 'Shipping', to: SHIPPING, icon: 'shipping' },
];

/** What is at hand along that way. */
export const SHELF_PAGES: NavItem[] = [
  { id: 'schedule', label: 'Schedule', to: '/schedule', icon: 'calendar' },
  { id: 'notes', label: 'Notes', to: NOTES, icon: 'notes' },
  { id: 'artifacts', label: 'Artifacts', to: '/artifacts', icon: 'artifacts' },
  { id: 'whiteboard', label: 'Whiteboard', to: '/whiteboard', icon: 'whiteboard' },
  { id: 'agent-graph', label: 'Agents', to: '/agent-graph', icon: 'graph' },
];

/** In the menu at the foot of the rail. */
export const MENU_PAGES: NavItem[] = [
  { id: 'settings', label: 'Settings', to: '/settings', icon: 'settings' },
  { id: 'analytics', label: 'Analytics', to: '/settings?tab=analytics', icon: 'analytics' },
  { id: 'docs', label: 'Docs', to: '/docs', icon: 'docs' },
];

export const PAGES: NavItem[] = [...WAY_PAGES, ...SHELF_PAGES, ...MENU_PAGES];

/** The pages that show the work of one project or of all. */
const OF_PROJECTS = [BOARD, PLAN, CHAT, NOTES];
export const showsProjects = (path: string) => OF_PROJECTS.includes(path);

/** The page an address belongs to; a page of the docs belongs to Docs, and one of the settings without an entry of its own to Settings. */
export function pageOf({ path, query }: Pick<RouteLocation, 'path' | 'query'>): NavItem | undefined {
  return PAGES.find((i) => i.to === `${path}?tab=${query.tab}`) ?? PAGES.find((i) => path === i.to || path.startsWith(`${i.to}/`));
}
