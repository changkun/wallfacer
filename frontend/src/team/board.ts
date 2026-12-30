// A board that a team shares, as its server tells it: first all of it, and from then on
// what has changed. The page of a workspace and that of the server show the same.
import type { RouteLocationRaw } from 'vue-router';
import type { AttachedFile, BoardPerson, BoardTask, BoardTaskDetail, BoardText, Project, SharedBoardView, Workspace } from '../api/types';
import { listed } from '../attachments/files';
import { t } from '../i18n';
import { isOver } from '../lib/taskStatus';
import { FIRST, UNNAMED, named } from '../projects/projects';
import type { BodyOf } from '../stores/call';
import type { ListedFile } from '../ui/FileList.vue';

/** What a person does on a board. The page of the server asks it itself, and a workspace asks its computer. */
export interface BoardRequests {
  /** All of a task: its text, what was said and what has happened. */
  read: (task: string, signal: AbortSignal) => Promise<BoardTaskDetail>;
  write: (task: BodyOf<'POST /team/tasks'>) => Promise<BoardTask>;
  rewrite: (task: string, text: BodyOf<'PATCH /team/tasks/{task}'>) => Promise<unknown>;
  withdraw: (task: string) => Promise<unknown>;
  /** Takes a task, asks somebody to take it, declines or gives it back. */
  handOn: (task: string, step: BodyOf<'POST /team/tasks/{task}/owner'>) => Promise<unknown>;
  /** Puts a task behind another one in the backlog, or first when after is empty. */
  move: (task: string, after: string) => Promise<unknown>;
  say: (task: string, text: string) => Promise<unknown>;
  /** Gives the board another name or owner. */
  change: (change: BodyOf<'PATCH /team'>) => Promise<unknown>;
  /** Ends the board. The answer is the workspace that has shown it, on its computer. */
  takeDown: () => Promise<Workspace | null>;
}

export interface TeamBoard {
  view: SharedBoardView;
  /** It is shown by a workspace, whose computer works on the tasks of the person. */
  here: boolean;
  ask: BoardRequests;
  /** The page with a task open. */
  link: (task: string) => RouteLocationRaw;
  /** Hands over a file that is to go with the text of a task. */
  keep: (file: File) => Promise<AttachedFile>;
  /** The address of the files that the texts name. */
  files: string;
  /** The first one is that of all work of which nobody says another one. */
  projects: Pick<Project, 'id' | 'name' | 'closed'>[];
  /** The name of the project of a task where its card says it, or ''. */
  beside: (project: string) => string;
}

/** The projects that the board of a team has. The server knows the first one only when somebody has changed it. */
export const projectsOn = ({ projects }: SharedBoardView): TeamBoard['projects'] => [
  named(projects.find((p) => p.id === FIRST) ?? { id: FIRST, name: UNNAMED }), ...projects.filter((p) => p.id),
];

/** A file that the text of a task names, as a list shows it. */
export function fileOn({ files }: Pick<TeamBoard, 'files'>, file: BoardText['files'][number]): ListedFile {
  return file.missing ? missingFile(file) : listed(file, `${files}/${file.id}`);
}
export const missingFile = ({ id, name, size }: AttachedFile): ListedFile => (
  { id, name, size, picture: false, note: { text: t('Not available'), title: t('This file is not on the team server') } });

/** The board after news of it. Nobody says when a task that is over leaves it. */
export function merged(was: SharedBoardView | undefined, news: SharedBoardView): SharedBoardView {
  const changed = new Set(news.tasks.map((t) => t.id));
  const stays = news.whole || !was ? [] : was.tasks.filter((t) => !changed.has(t.id));
  const now = Date.now();
  return { ...news, tasks: [...stays, ...news.tasks].filter((t) => !t.gone && !(t.leaves && Date.parse(t.leaves) <= now)) };
}

export const personOf = ({ people }: SharedBoardView, id: string): BoardPerson | undefined => people.find((p) => p.id === id);

/** What to call a person in a sentence that does not begin with them. */
export const nameOf = (view: SharedBoardView, id: string): string => (id === view.you ? t('you') : personOf(view, id)?.name ?? t('someone'));

/** The same at the beginning of a sentence, or alone. */
export const titleOf = (view: SharedBoardView, id: string): string => (id === view.you ? t('You') : personOf(view, id)?.name ?? t('Someone'));

/** Whom a task waits for. */
export const waitsFor = (view: SharedBoardView, id: string): string => (id === view.you ? t('Waiting for you') : t('Waiting for {0}', nameOf(view, id)));

/** The tasks of the board that have to be done before this one. */
export function needsOf(view: SharedBoardView, task: Pick<BoardTask, 'needs'>): BoardTask[] {
  return task.needs.flatMap((id) => view.tasks.find((t) => t.id === id && !isOver(t)) ?? []);
}

/** What a repository is called without its host. */
export const shortRepository = (address: string) => address.split('/').slice(1).join('/') || address;

/** What the address of a pull request is called. */
export const pullName = (address: string) => `#${/\/(\d+)\/?$/.exec(address)?.[1] ?? ''}`;

/** Whose tasks a page shows: everybody's, those that nobody has, or those of one person. */
export const EVERYBODY = '';
export const NOBODY = 'nobody';

export function whoseChoices({ people, you, tasks }: SharedBoardView) {
  const owners = new Set(tasks.map((t) => t.owner));
  return [
    { value: EVERYBODY, label: t('Everyone') },
    { value: NOBODY, label: t('Unassigned') },
    ...people.filter((p) => p.id === you).map((p) => ({ value: p.id, label: t('You') })),
    ...people.filter((p) => p.id !== you && (p.sees || owners.has(p.id))).map((p) => ({ value: p.id, label: p.name })),
  ];
}

export const isOf = ({ owner }: Pick<BoardTask, 'owner'>, whose: string) => whose === EVERYBODY || owner === (whose === NOBODY ? '' : whose);
