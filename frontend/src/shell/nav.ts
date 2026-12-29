// The pages of the console: one source for the rail, the top bar, the window's
// title and the search, so a page has one name everywhere.
import type { RouteLocation } from 'vue-router';
import type { IconName } from '../ui/icons';
import { AGENTS, BOARD, CHAT, FILES, NOTES, PLAN, SHIPPING } from '../lib/links';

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

/** What a phone has at hand on every page, the most used beside each other. */
export const PHONE_PAGES: NavItem[] = ['chat', 'board', 'plan', 'shipping'].map((id) => WAY_PAGES.find((p) => p.id === id)!);

/** What is at hand along that way. */
export const SHELF_PAGES: NavItem[] = [
  { id: 'schedule', label: 'Schedule', to: '/schedule', icon: 'calendar' },
  { id: 'notes', label: 'Notes', to: NOTES, icon: 'notes' },
  { id: 'files', label: 'Files', to: FILES, icon: 'folder' },
  { id: 'whiteboard', label: 'Whiteboard', to: '/whiteboard', icon: 'whiteboard' },
  { id: 'agents', label: 'Agents', to: AGENTS, icon: 'graph' },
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

/** The page that an address is on or below. */
export const pageAt = (path: string): NavItem | undefined => PAGES.find((i) => path === i.to || path.startsWith(`${i.to}/`));

/** The entry of the navigation that an address belongs to: Analytics has one, and is one of the settings. */
export function pageOf({ path, query }: Pick<RouteLocation, 'path' | 'query'>): NavItem | undefined {
  return PAGES.find((i) => i.to === `${path}?tab=${query.tab}`) ?? pageAt(path);
}
