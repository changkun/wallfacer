// The search over a workspace that has one thing of every type, and what a
// person sees and does in it.
import { h } from 'vue';
import type { Agent, CalendarEvent, ChatSession, Flow, Task } from '../src/api/types';
import type { Entry as Note } from '../src/notes/server';
import CommandPalette from '../src/shell/CommandPalette.vue';
import { useTaskStore } from '../src/stores/tasks';
import { useUiStore } from '../src/stores/ui';
import { aChat, serveChats, specTree } from './chat';
import { fill, openWorkspace, settle, show, stores, together, type Answers } from './page';
import { aSpec } from './specs';
import { aTask } from './task';

const at = (day: number) => `2026-09-${String(day).padStart(2, '0')}T10:00:00Z`;
/** A task that was last changed on a day of September. */
export const task = (id: string, title: string, status: Task['status'], day: number, rest: Partial<Task> = {}) =>
  aTask({ id, title, status, prompt: `do ${id}`, created_at: at(day), updated_at: at(day), ...rest });
export const chat = (id: string, name: string, day: number, rest: Partial<ChatSession> = {}) => aChat(id, name, { updated: at(day), ...rest });

export const note = (id: string, title: string, rest: Partial<Note> = {}): Note =>
  ({ id, name: title, at: at(3), people: [], about: '', state: '', open: 0, ...rest }) as Note;
/** An event of an hour on a day of September, at ten. */
export const event = (uid: string, title: string, day: number, rest: Partial<CalendarEvent> = {}): CalendarEvent =>
  ({ calendar: 'work', uid, title, start: `2026-09-${String(day).padStart(2, '0')}T10:00:00`, end: `2026-09-${String(day).padStart(2, '0')}T11:00:00`, ...rest });

const FLOWS = [
  { slug: 'implement', name: 'Implement', builtin: true }, { slug: 'careful', name: 'Careful change', description: 'A plan comes first' },
] as Flow[];
const AGENTS = [
  { slug: 'impl', title: 'Implementation', builtin: true }, { slug: 'planner', title: 'Planner' },
] as Agent[];

export const TASKS = [
  task('aaaaaaaa', 'Ship the sheet', 'backlog', 4),
  task('bbbbbbbb', 'Fix the rail', 'waiting', 5, { worktree_paths: { '/srv/app': '/w/app' } }),
  task('eeeeeeee', 'Nightly audit', 'backlog', 9, { kind: 'routine', routine_interval_seconds: 86400 }),
];

/** Answers can be replaced and added, as for serve(). */
export async function openSearch<Call extends string>({ tasks = TASKS, chats = [chat('one', 'Names of the parts', 3)], answers, busy = '', seed = '', workspace = 'one' }: {
  tasks?: Task[]; chats?: ChatSession[]; answers?: Answers<Call>; busy?: string; seed?: string; workspace?: string;
} = {}) {
  const pinia = stores();
  const server = serveChats(chats, together({
    'GET /tasks/search': [],
    'GET /api/docs-search': [],
    'GET /notes': { notes: [] },
    'GET /api/schedule/search': [],
    'GET /files': { files: ['app/style.css', 'app/week.html'] },
    'GET /pages': { pages: [{ folder: '/kept/one/pages', path: 'Release plan.html', part: false, url: '/page/TICKET/Release%20plan.html', size: 1, modified: at(3) }] },
    'GET /api/flows': FLOWS,
    'GET /api/agents': AGENTS,
    'GET /specs/tree': specTree(aSpec('specs/a.md', { title: 'Alpha' })),
  }, answers));
  if (busy) server.state.busy.push(busy);
  openWorkspace(workspace);
  useTaskStore().replace(tasks);
  const ui = useUiStore();
  const page = await show({ render: () => [h('button', { id: 'behind' }, 'Behind'), ui.showPalette ? h(CommandPalette) : null] }, { pinia });
  document.getElementById('behind')!.focus();
  ui.openPaletteWith(seed);
  await settle();
  return { ...page, server };
}

export const field = () => document.querySelector<HTMLInputElement>('[role="combobox"]')!;
const words = (el: Element | null | undefined) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();
const name = (row: Element | null) => words(row?.querySelector('.palette-title'));
export const rowOf = (title: string) => [...document.querySelectorAll<HTMLElement>('[role="row"]')].find((r) => name(r) === title)!;
/** All that a row says about a thing. */
export const says = (title: string) => [...rowOf(title).querySelector('[role="gridcell"]')!.children].map(words).join(' · ');
export const selected = () => name(document.querySelector('[role="row"][aria-selected="true"]'));
/** The names of the rows under each heading, from the top. */
export const groups = () => Object.fromEntries([...document.querySelectorAll('[role="rowgroup"]')]
  .map((g) => [words(g.querySelector('.palette-heading')), [...g.querySelectorAll('[role="row"]')].map(name)]));
export const type = () => words(document.querySelector('[role="radio"][aria-checked="true"]'));
/** What the open menu offers, without the second lines. */
export const menu = () => [...document.querySelectorAll('[role="menuitem"] .app-menu__text')].map((m) => m.firstChild!.textContent!.trim());
export const isOpen = () => !!document.querySelector('[role="dialog"][aria-label="Search"]');

/** Types a text and waits until the server was asked for it. */
export async function look(text: string) {
  await fill(field(), text);
  await new Promise((r) => { setTimeout(r, 230); });
  await settle();
}
