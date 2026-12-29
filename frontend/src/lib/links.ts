// The addresses of the console that other screens link to.
import type { RouteLocationPathRaw } from 'vue-router';
import { dateField, dayNamedBy } from './days';
import { instant } from './format';

export const BOARD = '/board';

/** The board with a task open, on the tab that is named. */
export function taskLink(id: string, tab?: string): RouteLocationPathRaw {
  return { path: BOARD, query: tab ? { task: id, tab } : { task: id } };
}

/** The map of the plan with a task open over it. */
export const taskOnMap = (id: string): RouteLocationPathRaw => ({ path: PLAN, query: { view: 'map', task: id } });

/** The task that lies open over the page of an address: over the board, or over the map of the plan. */
export function taskIn({ path, query }: { path: string; query: Record<string, unknown> }): string {
  const lies = path === BOARD || (path === PLAN && query.view === 'map');
  return lies && typeof query.task === 'string' ? query.task : '';
}

/** Where to see tasks that were just made, and what a link there is called. */
export function newTasks(ids: string[]): { label: string; to: RouteLocationPathRaw } {
  return { label: 'Open', to: ids.length === 1 ? taskLink(ids[0]) : { path: BOARD } };
}

export const ROUTINES: RouteLocationPathRaw = { path: '/schedule', query: { tab: 'routines' } };

export const CHAT = '/chat';

/** The chat that is chosen. Without a view, a narrow screen begins with what waits and a new chat. */
export const OPEN_CHAT: RouteLocationPathRaw = { path: CHAT, query: { view: 'chat' } };

/** The list of the chats, which a narrow screen has no room for beside a chat. */
export const ALL_CHATS: RouteLocationPathRaw = { path: CHAT, query: { view: 'all' } };

/** Where a phone enters the code that the settings show. */
export const CONNECT = '/connect';

export const PLAN = '/plan';

/** The plan as a list, with nothing open. */
export const SPECS: RouteLocationPathRaw = { path: PLAN, query: { view: 'list' } };

/** What comes next in the plan, which a narrow screen shows in place of the list. */
export const NEXT: RouteLocationPathRaw = { path: PLAN, query: { view: 'next' } };

/** The plan with a column for each status. */
export const COLUMNS: RouteLocationPathRaw = { path: PLAN, query: { view: 'columns' } };

/** The plan as a map of what depends on what. */
export const MAP: RouteLocationPathRaw = { path: PLAN, query: { view: 'map' } };

/**
 * The plan with a spec open. Two folders of a workspace can have a spec at the
 * same path; without a folder, the first that has one is meant.
 */
export function specLink(path: string, folder?: string): RouteLocationPathRaw {
  return { path: PLAN, query: folder ? { spec: path, folder } : { spec: path } };
}

/** The plan with the prompt of a task open. */
export function promptLink(id: string): RouteLocationPathRaw {
  return { path: PLAN, query: { task: id } };
}

export const NOTES = '/notes';

/** The page of a note. */
export function noteLink(id: string): RouteLocationPathRaw {
  return { path: `${NOTES}/${encodeURIComponent(id)}` };
}

/** The note that an address names, '' for the list of them, and undefined for another page. */
export function noteIn(path: string): string | undefined {
  const [, page, id = ''] = /^(\/notes)(?:\/([^/]*))?\/?$/.exec(path) ?? [];
  if (page !== NOTES) return undefined;
  try { return decodeURIComponent(id); } catch { return id; }
}

/** The week of an event, with the event open. */
export function eventLink({ uid, start, all_day }: { uid: string; start: string; all_day?: boolean }): RouteLocationPathRaw {
  const day = dateField(all_day ? dayNamedBy(start) : instant(start));
  return { path: '/schedule', query: { tab: 'week', day, event: uid, at: start } };
}

export const AGENTS = '/agents';
/** The page of a workflow, and of an agent, by their short names. */
export const workflowLink = (slug: string): RouteLocationPathRaw => ({ path: `${AGENTS}/workflow/${slug}` });
export const agentLink = (slug: string): RouteLocationPathRaw => ({ path: `${AGENTS}/agent/${slug}` });
/** The page that makes a new one, from a copy of another when that is named. */
export const newLink = (what: 'workflow' | 'agent', from?: string): RouteLocationPathRaw => ({ path: `${AGENTS}/new/${what}${from ? `/${from}` : ''}` });

/** What an address below that names: one that there is, or a new one and what it is a copy of. Nothing for the page itself. */
export function agentsIn(path: string): { what?: 'workflow' | 'agent'; slug?: string; from?: string } {
  const [, isNew, what, name] = /^\/agents\/(new\/)?(workflow|agent)(?:\/([^/]+))?\/?$/.exec(path) ?? [];
  if (!what || !(isNew || name)) return {};
  return { what: what as 'workflow' | 'agent', [isNew ? 'from' : 'slug']: name };
}

export const SHIPPING = '/shipping';

/** The page of a change of a repository, by its last commit. */
export function commitLink(folder: string, commit: string): RouteLocationPathRaw {
  return { path: `${SHIPPING}/commit`, query: { folder, commit } };
}

/** The page on which a person reviews a pull request of a repository. */
export function reviewLink(folder: string, number: number): RouteLocationPathRaw {
  return { path: `${SHIPPING}/review`, query: { folder, number: String(number) } };
}

export const FILES = '/files';

export const WHITEBOARD = '/whiteboard';

export function drawingLink(id: string): RouteLocationPathRaw {
  return { path: WHITEBOARD, query: { drawing: id } };
}

/**
 * A file of the workspace, and the line to go to. A path that is not absolute begins in
 * the first folder. Pressed again, it leads there again.
 */
export function fileLink(path: string, line?: number): RouteLocationPathRaw {
  return { path: FILES, query: line ? { file: path, line: String(line) } : { file: path }, force: true };
}

/** What is in a folder of the workspace, as a page of its own. */
export function folderLink(path: string): RouteLocationPathRaw {
  return { path: FILES, query: { folder: path } };
}

/** The pages of the settings that are about one workspace. */
export type WorkspacePage = 'workspace' | 'hooks' | 'shipping' | 'team' | 'linear-teams';

/** A page of the settings of a workspace: the one that the tab shows, unless another is named by its ID. */
export function workspaceSettings(page: WorkspacePage = 'workspace', of?: string): RouteLocationPathRaw {
  return { path: '/settings', query: of ? { tab: page, of } : { tab: page } };
}

/** The file with hooks of a repository of the workspace on screen, open where a person reads and allows it. */
export function hookFileLink(folder: string): RouteLocationPathRaw {
  return { path: '/settings', query: { tab: 'hooks', repository: folder } };
}

/** Where the person chooses what writes down what is said. */
export const SETTINGS_RECORDING: RouteLocationPathRaw = { path: '/settings', query: { tab: 'recording' } };

export const INBOX = '/inbox';
export const PROJECTS = '/projects';

/** What stands for the first project of a workspace in an address, because its ID is empty. */
const FIRST = 'first';
export const projectLink = (id: string, chat?: string) => ({ path: `${PROJECTS}/${id || FIRST}`, ...(chat && { query: { chat } }) });
/** The project that an address is about. */
export const projectIn = (param: string) => (param === FIRST ? '' : param);
