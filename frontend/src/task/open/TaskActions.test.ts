import { beforeEach, expect, test } from 'vitest';
import type { TaskRecord } from '../../api/types';
import { control, press, Refusal, serve, settle, show, stores, textsIn, windowIs, type Answers } from '../../../tests/page';
import { aTask } from '../../../tests/task';
import { useToastStore } from '../../ui/toast';
import { useReplyStore } from './reply';
import TaskActions from './TaskActions.vue';

const NONE = { repositories: [{ repository: 'o/r', branch: 'task/1', pull_request: null, unknown: false }], offered: true };

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

async function open<Call extends string = never>(answers?: Answers<Call>, task: Partial<TaskRecord> = {}) {
  const server = serve({ 'GET /tasks/t1/pr': NONE }, answers);
  const { router } = await show(TaskActions, { pinia, props: { task: aTask({ id: 't1', status: 'waiting', branch_name: 'task/1', worktree_paths: { '/srv/app': '/copy' }, ...task }) } });
  await press('More actions');
  return { server, router };
}
const entries = () => [...document.querySelectorAll('[role="menuitem"]')].map(textsIn);

test('the main step is dark until something is written, which is sent first', async () => {
  await open();
  const isDark = () => !control('Merge').classList.contains('ghost');
  expect(isDark()).toBe(true);
  useReplyStore().write('t1', 'Shorter, please');
  await settle();
  expect(isDark()).toBe(false);
});

test('work is accepted for a pull request', async () => {
  const { server } = await open({ 'POST /tasks/t1/done': {} });
  await press('Create pull request');
  expect(server.sent('POST /tasks/t1/done')).toEqual([{ pull_request: true }]);
});

test('work that is not accepted says why', async () => {
  await open({ 'POST /tasks/t1/done': new Refusal(409, 'The task does not wait for you any more.') });
  await press('Create pull request');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The task was not changed. The task does not wait for you any more.']);
});

test.each([
  ['would go into one by itself', { offered: false }, {}],
  ['is at work', {}, { status: 'in_progress' as const }],
  ['has changed nothing', {}, { unchanged: true }],
])('work that %s is not offered one', async (_, answer, task) => {
  await open({ 'GET /tasks/t1/pr': { ...NONE, ...answer } }, task);
  expect(entries().join()).not.toContain('pull request');
});

test('without a connection it leads to where there is one', async () => {
  const { router } = await open({ 'GET /tasks/t1/pr': new Refusal(401, 'Not connected', 'github_not_connected') });
  await press(/^Create pull request/);
  await settle();
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=github');
});

test('what could not be loaded says why, and a press asks again', async () => {
  let fails = true;
  const { server } = await open({ 'GET /tasks/t1/pr': () => (fails ? new Refusal(502, 'GitHub does not answer.') : NONE), 'POST /tasks/t1/done': {} });
  expect(entries().join()).toContain('Create pull request Not loaded. GitHub does not answer.');
  fails = false;
  await press(/^Create pull request/);
  expect(server.sent('POST /tasks/t1/done')).toEqual([]);
  await press('More actions');
  expect(entries()).toContain('Create pull request');
  expect(control('Merge').classList).toContain('actions__main');
});

test('on a phone, where its line in a list has no button, a task that waits to start is started at the foot of its page', async () => {
  windowIs(390);
  const { server } = await open({ 'PATCH /tasks/t1': aTask({ id: 't1', status: 'in_progress' }) }, { status: 'backlog', branch_name: '', worktree_paths: {} });
  expect(control('Start').closest('.topbar')).toBeNull();
  await press('Start');
  expect(server.sent('PATCH /tasks/t1')).toEqual([{ status: 'in_progress' }]);
});
