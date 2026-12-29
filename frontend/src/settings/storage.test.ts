import { expect, it } from 'vitest';
import type { Storage, StoredCopy } from '../api/types';
import { useToastStore } from '../ui/toast';
import { aWorkspace, control, openWorkspace, press, Refusal, serve, show, stores, type Answers } from '../../tests/page';
import StorageTab from './StorageTab.vue';

const GB = 1024 ** 3;
const copy = (task: string, more: Partial<StoredCopy> = {}): StoredCopy => ({
  task, title: task, status: 'waiting', workspace: 'w1', name: 'shop', used_at: new Date(Date.now() - 3 * 86_400_000).toISOString(), bytes: GB, here: true, ...more,
});
const text = () => document.body.textContent!.replace(/\s+/g, ' ');

async function open<Call extends string>(first: Storage, answers?: Answers<Call>) {
  const state = { is: first };
  const server = serve({ 'GET /api/storage': () => state.is }, answers);
  const pinia = stores();
  openWorkspace('w1', ['/w/shop']);
  const page = await show(StorageTab, { pinia });
  return { ...page, server, state };
}

it('lists what each task takes, and frees it', async () => {
  const { state, server } = await open({ copies: [copy('Export', { bytes: 2 * GB }), copy('Import', { here: false, bytes: 1024 })], others: 3 * GB }, {
    'DELETE /api/storage/Export': () => { state.is = { copies: [copy('Export', { here: false, bytes: 2048 })], others: 0 }; return { status: 'ok' }; },
  });
  expect(text()).toContain('Working copies5 GB');
  expect(text()).toContain('Exportshop · last used 3d ago');
  expect(text()).toContain('Importshop · last used 3d ago · files deleted');
  expect(text()).toContain('In other workspaces3 GB');
  expect(document.querySelectorAll('.btn')).toHaveLength(1);
  expect(control('Free space: Export').title).toBe('Deletes the files, keeps the changes');
  await press('Free space: Export');
  expect(server.sent('DELETE /api/storage/Export')).toHaveLength(1);
  expect(text()).not.toContain('Free space');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['Files deleted. They are restored when the task continues.']);
});

it('offers nothing for a task at work, and says why another one keeps its files', async () => {
  await open({ copies: [copy('Export', { status: 'in_progress' }), copy('Import')], others: 0 }, {
    'DELETE /api/storage/Import': new Refusal(409, 'An agent, a review or a preview works with the files of this task now.', 'task_files_in_use'),
  });
  expect(document.querySelector('[aria-label="Free space: Export"]')).toBeNull();
  await press('Free space: Import');
  expect(useToastStore().toasts.map((t) => t.message).join()).toContain('works with the files of this task now');
});

it('opens a task, also one of another workspace', async () => {
  const { router, server } = await open({ copies: [copy('Export'), copy('Index', { workspace: 'w2', name: 'docs' })], others: 0 }, {
    'POST /api/workspaces/w2/open': aWorkspace('w2', ['/w/docs']),
    'GET /tasks': [],
  });
  await press('Export');
  expect(router.currentRoute.value.query.task).toBe('Export');
  expect(server.sent('POST /api/workspaces/w2/open')).toHaveLength(0);
  await press('Index');
  expect(server.sent('POST /api/workspaces/w2/open')).toHaveLength(1);
  expect(router.currentRoute.value.query.task).toBe('Index');
});

it('shows the largest at first', async () => {
  await open({ copies: Array.from({ length: 25 }, (_, i) => copy(`Task ${i + 1}`)), others: 0 });
  expect(text()).not.toContain('Task 21');
  await press('Show all 25');
  expect(text()).toContain('Task 25');
});

it('says that there is nothing', async () => {
  await open({ copies: [], others: 0 });
  expect(text()).toContain('No working copies.');
});
