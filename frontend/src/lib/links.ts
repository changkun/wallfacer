// The addresses of the console that other screens link to.
import type { LocationQuery, LocationQueryRaw, RouteLocation, RouteLocationPathRaw } from 'vue-router';
import { dateField, dayNamedBy } from './days';
import { instant } from './format';
import { t } from '../i18n';

export const BOARD = '/board';

/** What waits for the person in all of their workspaces. */
export const INBOX = '/inbox';

/** The board with a task open, on the tab that is named. */
export function taskLink(id: string, tab?: string): RouteLocationPathRaw {
  return { path: BOARD, query: tab ? { task: id, tab } : { task: id } };
}

/** The map of the plan with a task open over it. */
export const taskOnMap = (id: string): RouteLocationPathRaw => ({ path: PLAN, query: { view: 'map', task: id } });

/** The task that lies open over the page of an address: over the board, the Inbox, the map of the plan, a chat, or a project. */
export function taskIn({ path, query }: { path: string; query: Record<string, unknown> }): string {
  const lies = path === BOARD || path === INBOX || path === CHAT || (path === PLAN && query.view === 'map') || projectOf(path) !== undefined;
  return lies && typeof query.task === 'string' ? query.task : '';
}

/** Where to see tasks that were just made, and what a link there is called. */
export function newTasks(ids: string[]): { label: string; to: RouteLocationPathRaw } {
  return { label: t('Open'), to: ids.length === 1 ? taskLink(ids[0]) : { path: BOARD } };
}

export const ROUTINES: RouteLocationPathRaw = { path: '/schedule', query: { tab: 'routines' } };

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
  return { path: '/schedule', query: { view: 'week', day, event: uid, at: start } };
}

type Definition = 'workflow' | 'agent';
const agentsWith = (query: LocationQueryRaw): RouteLocationPathRaw => ({ path: '/settings', query: { tab: 'agents', ...query } });

/** The page of the settings with the workflows and the agents. */
export const AGENTS = agentsWith({});
/** The page of a workflow, and of an agent, by their short names. */
export const workflowLink = (slug: string) => agentsWith({ workflow: slug });
export const agentLink = (slug: string) => agentsWith({ agent: slug });
/** The page that makes a new one, from a copy of another or, for an agent, from a template. */
export const newLink = (what: Definition, of: { from?: string; template?: string } = {}) => agentsWith({ new: what, ...of });

/** What an address of that page names: one that there is, or a new one and what it is a copy of. Nothing for the page itself. */
export function agentsIn({ new: made, workflow, agent, from }: LocationQuery): { what?: Definition; slug?: string; from?: string } {
  if (made === 'workflow' || made === 'agent') return { what: made, from: from ? String(from) : undefined };
  if (workflow) return { what: 'workflow', slug: String(workflow) };
  return agent ? { what: 'agent', slug: String(agent) } : {};
}

/** Whether two addresses show the same agent or workflow, or the same new one. */
export function sameDefinition(a: RouteLocation, b: RouteLocation): boolean {
  const named = ({ path, query }: RouteLocation) => [path, query.tab, ...Object.values(agentsIn(query)), query.template].join(' ');
  return named(a) === named(b);
}

/** Where it is what the page showed at an address below /agents, which it had before. */
export function agentsAt(path: string): RouteLocationPathRaw {
  const [, isNew, what, name = ''] = /^\/agents\/(new\/)?(workflow|agent)(?:\/([^/]+))?\/?$/.exec(path) ?? [];
  if (!what || !(isNew || name)) return AGENTS;
  const slug = decodeURIComponent(name);
  if (isNew) return newLink(what as Definition, slug ? { from: slug } : {});
  return what === 'workflow' ? workflowLink(slug) : agentLink(slug);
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

export const ARTIFACTS = '/artifacts';

/** Something that an agent made to be looked at, and the line of its source to go to. */
export function artifactLink(path: string, line?: number): RouteLocationPathRaw {
  return { path: ARTIFACTS, query: line ? { file: path, line: String(line) } : { file: path }, force: true };
}

/** What is in a folder of the workspace, as a page of its own. */
export function folderLink(path: string): RouteLocationPathRaw {
  return { path: FILES, query: { folder: path } };
}

/** The pages of the settings that are about one workspace. */
export type WorkspacePage = 'workspace' | 'hooks' | 'shipping' | 'team' | 'linear-teams' | 'inbox';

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

export const PROJECTS = '/projects';
export const GETTING_STARTED = '/docs/guide/getting-started';

/** The projects with those that are closed. */
export const CLOSED_PROJECTS: RouteLocationPathRaw = { path: PROJECTS, query: { closed: '1' } };

/** What stands for the first project of a workspace in an address, because its ID is empty. */
const FIRST = 'first';
/** What an address calls a project. */
export const projectNamed = (id: string) => id || FIRST;
export const projectLink = (id: string, chat?: string) => ({ path: `${PROJECTS}/${projectNamed(id)}`, ...(chat && { query: { chat } }) });
/** The project that an address is about. */
export const projectIn = (param: string) => (param === FIRST ? '' : param);
/** The project whose page has this path. */
export function projectOf(path: string): string | undefined {
  const param = path.startsWith(`${PROJECTS}/`) ? path.slice(PROJECTS.length + 1).split('/')[0] : '';
  return param ? projectIn(decodeURIComponent(param)) : undefined;
}

/** The page of the chats that belong to no project. */
export const CHAT = '/chat';
/** A chat, on the page of its project if it has one. */
export const chatLink = (chat: string, project = ''): RouteLocationPathRaw => (project ? projectLink(project, chat) : { path: CHAT, query: { chat } });
/** The list of the chats that belong to no project. */
export const ALL_CHATS: RouteLocationPathRaw = { path: CHAT, query: { view: 'history' } };

/** Where the person connects an account that has models. */
export const SETTINGS_MODELS: RouteLocationPathRaw = { path: '/settings', query: { tab: 'models' } };
