// What a new chat on the page of a project has above its field.
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { aChat, message } from '../../tests/chat';
import { Refusal, press, settle, stores, windowIs } from '../../tests/page';
import { openProject } from '../../tests/project';
import { minutesAgo } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import { useUiStore } from '../stores/ui';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { vi.useFakeTimers({ now: new Date().setHours(12, 0, 0, 0), toFake: ['Date'] }); pinia = stores(); windowIs(1440); });
afterEach(() => { vi.useRealTimers(); });

const hoursAgo = (n: number) => minutesAgo(n * 60);
const NEW = '/projects/p1?chat=new';
const above = () => document.querySelector('section[aria-labelledby="before-chat"]');
const rows = () => [...above()!.querySelectorAll('a.list-row')].map((el) => `${el.querySelector('svg')!.getAttribute('aria-label')}: ${[...el.querySelectorAll('.list-row__name, .list-row__end')].map((part) => part.textContent).join(' ')}`);
const aNote = (id: string, name: string, more: object) => ({ id, name, at: hoursAgo(5), project: 'p1', state: 'done' as const, open: 0, ...more });
const merged = (id: string, hours: number) => aTask({ id, title: id, project: 'p1', status: 'done', updated_at: hoursAgo(hours), commit_hashes: { '/srv/app': 'abc' } });

it('is what was changed last in the project: chats, notes and finished tasks, each with its way', async () => {
  const { router } = await openProject({
    pinia, at: NEW, chats: [aChat('b', 'Doubled rows', { project: 'p1', updated: hoursAgo(1) }), aChat('a', 'Rail', { updated: hoursAgo(1) })],
    tasks: [merged('Read entries', 2), aTask({ id: 'w', title: 'Waits', project: 'p1', status: 'waiting' }), aTask({ id: 'o', title: 'Other', status: 'done' })],
    answers: { 'GET /agent/messages': () => [message('user', 'Rows are doubled')], 'GET /notes': { notes: [aNote('n1', 'Planning', {}), aNote('n2', 'Elsewhere', { project: '' })] } },
  });
  expect(above()!.querySelector('h2')!.textContent).toBe('Recent');
  expect(rows()).toEqual(['Chat: Doubled rows 1h ago', 'Merged: Read entries 2h ago', 'Note: Planning 5h ago']);
  await press(/^Doubled rows/, above() as HTMLElement);
  expect(router.currentRoute.value.fullPath).toBe('/projects/p1?chat=b');
  expect(above()).toBeNull();
});

it('is no more than six', async () => {
  await openProject({ pinia, at: NEW, tasks: Array.from({ length: 9 }, (_, i) => merged(`Task ${i}`, i + 1)) });
  expect(rows().map((r) => r.slice(8, 14))).toEqual(['Task 0', 'Task 1', 'Task 2', 'Task 3', 'Task 4', 'Task 5']);
});

it('says how to begin in a project in which nothing was done yet', async () => {
  await openProject({ pinia, at: NEW });
  expect(above()!.querySelector('h2')!.textContent).toBe('Get started');
  await press(/^New task/, above() as HTMLElement);
  expect(useUiStore().newTask).toBe(true);
  await press(/^New note/, above() as HTMLElement);
  await settle();
  expect(document.activeElement?.closest('.project-notes'), 'the field for the note has the focus').not.toBeNull();
});

it('goes without the notes when they cannot be loaded', async () => {
  await openProject({ pinia, at: NEW, chats: [aChat('b', 'Doubled rows', { project: 'p1', updated: hoursAgo(1) })], answers: { 'GET /notes': new Refusal(500, 'The folder cannot be read.') } });
  expect(rows()).toEqual(['Chat: Doubled rows 1h ago']);
});
