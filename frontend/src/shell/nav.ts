// The pages of the console: one source for the rail, the top bar, the window's
// title and the search, so a page has one name everywhere.
import type { RouteLocation } from 'vue-router';
import type { IconName } from '../ui/icons';
import { ARTIFACTS, BOARD, FILES, INBOX, NOTES, PLAN, PROJECTS, SHIPPING, WHITEBOARD } from '../lib/links';
import { t } from '../i18n';

export interface NavItem {
  id: string;
  label: string;
  to: string;
  icon: IconName;
}

/** What is about the workspace, above its projects. */
export const FIRST_PAGES: NavItem[] = [
  { id: 'inbox', label: t('Inbox'), to: INBOX, icon: 'bell' },
  { id: 'schedule', label: t('Schedule'), to: '/schedule', icon: 'calendar' },
];

/** Pages that share one entry of the navigation, with a tab for each. */
export interface NavGroup {
  id: string;
  label: string;
  icon: IconName;
  pages: readonly NavItem[];
}

/** What a person has in mind, and what there is as a file. */
export const PAGE_GROUPS: readonly NavGroup[] = [
  {
    id: 'ideas', label: t('Ideas'), icon: 'idea', pages: [
      { id: 'notes', label: t('Notes'), to: NOTES, icon: 'notes' },
      { id: 'whiteboard', label: t('Whiteboard'), to: WHITEBOARD, icon: 'whiteboard' },
    ],
  },
  {
    id: 'library', label: t('Library'), icon: 'folder', pages: [
      { id: 'files', label: t('Files'), to: FILES, icon: 'folder' },
      { id: 'artifacts', label: t('Artifacts'), to: ARTIFACTS, icon: 'artifacts' },
    ],
  },
];

/** The work of all projects, below them. */
export const WORK_PAGES: NavItem[] = [
  { id: 'board', label: t('Board'), to: BOARD, icon: 'board' },
  { id: 'shipping', label: t('Shipping'), to: SHIPPING, icon: 'shipping' },
];

/** The projects as a page, for a window without the sidebar. */
const PROJECT_PAGE: NavItem = { id: 'projects', label: t('Projects'), to: PROJECTS, icon: 'folder' };
const [INBOX_PAGE, SCHEDULE_PAGE] = FIRST_PAGES;
const [BOARD_PAGE] = WORK_PAGES;

/** What a phone has at hand on every page. */
export const PHONE_PAGES: NavItem[] = [INBOX_PAGE, PROJECT_PAGE, BOARD_PAGE, SCHEDULE_PAGE];

/** With a button of its own at the foot of the rail. */
export const SETTINGS_PAGE: NavItem = { id: 'settings', label: t('Settings'), to: '/settings', icon: 'settings' };

/** In the menu of the account beside it. */
export const ACCOUNT_PAGES: NavItem[] = [
  { id: 'analytics', label: t('Usage'), to: '/settings?tab=analytics', icon: 'analytics' },
  { id: 'docs', label: t('Docs'), to: '/docs', icon: 'docs' },
];

/** Of those, what a phone has behind More. The settings list the others. */
export const PHONE_MENU: NavItem[] = [SETTINGS_PAGE, ...ACCOUNT_PAGES.filter((p) => p.id !== 'analytics')];

/** Those without an entry: a project, the settings and the search lead to them. */
const FOUND_PAGES: NavItem[] = [
  { id: 'plan', label: t('Plan'), to: PLAN, icon: 'plan' },
  { id: 'agents', label: t('Agents'), to: '/settings?tab=agents', icon: 'graph' },
];

export const PAGES: NavItem[] = [...FIRST_PAGES, ...PAGE_GROUPS.flatMap((g) => g.pages), PROJECT_PAGE, ...WORK_PAGES, ...FOUND_PAGES, SETTINGS_PAGE, ...ACCOUNT_PAGES];

/** The page that an address is on or below. */
export const pageAt = (path: string): NavItem | undefined => PAGES.find((i) => path === i.to || path.startsWith(`${i.to}/`));

/** The page that an address belongs to by its name: Usage and Agents have one, and are among the settings. */
export function pageOf({ path, query }: Pick<RouteLocation, 'path' | 'query'>): NavItem | undefined {
  return PAGES.find((i) => i.to === `${path}?tab=${query.tab}`) ?? pageAt(path);
}

/** Which of these entries an address belongs to. A page of the settings that is none of them is at Settings. */
export function entryAt(entries: readonly NavItem[], route: Pick<RouteLocation, 'path' | 'query'>): NavItem | undefined {
  return [pageOf(route), pageAt(route.path)].find((p) => p && entries.includes(p));
}
