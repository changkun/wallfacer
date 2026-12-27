import { beforeEach, describe, expect, it } from 'vitest';
import { control, key, press, serve, settle, show, stores } from '../../tests/page';
import { settingsWith } from '../../tests/models';
import { aTask, onGitHub } from '../../tests/task';
import type { Task } from '../api/types';
import { usePreviews } from '../preview/previews';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useBoardStore } from './board';
import TaskCard from './TaskCard.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith({ model: 'gpt-5' });
});
const card = (over: Partial<Task>, props: Record<string, unknown> = {}) => show(TaskCard, { pinia, props: { task: aTask({ title: 'Say hello', ...over }), ...props } });
const text = (host: ParentNode, selector: string) => [...host.querySelectorAll(selector)].map((el) => el.textContent!.replace(/\s+/g, ' ').trim());

describe('a card', () => {
  it('opens the task by a link, whose name is the task’s', async () => {
    const { host } = await card({ id: 'a1' });
    expect(control('Say hello', host).getAttribute('href')).toBe('/board?task=a1');
  });

  it('shows the start of the prompt under a title, and never the first line twice', async () => {
    expect(text((await card({ prompt: 'Greet **everyone**' })).host, '.task-card__excerpt')).toEqual(['Greet everyone']);
    const { host } = await card({ title: '', prompt: 'Greet\nand wave' });
    expect(text(host, '.task-card__link')).toEqual(['Greet']);
    expect(text(host, '.task-card__excerpt')).toEqual(['and wave']);
  });

  it('says that a title is being found, with the prompt below', async () => {
    const { host } = await card({ title: '', title_generating: true, prompt: 'Greet\neveryone' });
    expect(text(host, '.task-card__link')[0]).toMatch(/Finding a title/);
  });

  it('leads to its app while that runs', async () => {
    const program = { name: 'web', phase: 'running' as const, framed: true };
    usePreviews().all = [{ of: 'a1', started_at: '2026-12-25T10:00:00Z', programs: [program] }];
    const { host } = await card({ id: 'a1', status: 'waiting' });
    expect(control('Preview: running', host).getAttribute('href')).toBe('/board?task=a1&tab=preview');
    usePreviews().all = [{ of: 'a1', started_at: '2026-12-25T10:00:00Z', programs: [program, { ...program, name: 'api', phase: 'ended', end: 'itself', code: 1 }] }];
    await settle();
    expect(control('Preview: ended with code 1', host)).toBeTruthy();
    usePreviews().all = [];
    await settle();
    expect(text(host, '.task-notes li')).toEqual([]);
  });

  it('shows what the agent answered once it has', async () => {
    const { host } = await card({ status: 'waiting', prompt: 'Greet', result: '## Done\n\nIt says hello.' });
    expect(text(host, '.task-card__excerpt')).toEqual(['Done It says hello.']);
  });

  it('names the model that will do it, also when the task leaves it open', async () => {
    const model = async (over: Partial<Task>) => text((await card(over)).host, '[title^="Model"]')[0];
    expect(await model({})).toBe('GPT-5');
    expect(await model({ model_override: 'claude-opus-4-6' })).toBe('Opus 4.6');
    expect(await model({ model_override: 'google/gemini-3' })).toBe('google/gemini-3');
    // A task of an earlier version names a program.
    expect(await model({ sandbox: 'claude' })).toBe('Claude');
    expect(await model({ environment: { sandbox: 'opencode', model_name: '' } as never })).toBe('Other providers');
  });

  it('says how far the base branch has gone on, and catches up with it', async () => {
    const server = serve({ 'POST /tasks/t1/sync': {} });
    await card({ status: 'waiting', worktree_paths: { '/r': '/w' } }, { behind: 3 });
    expect(text(document, '.task-notes > li').at(-1)).toMatch(/^3 commits behind/);
    await press('Sync');
    expect(server.calls.map((c) => c.call)).toContain('POST /tasks/t1/sync');
  });

  it('waits for GitHub without a step for the person', async () => {
    serve({});
    // A pull request is only brought up to date when its repository wants it so.
    await card({ ...onGitHub(7), worktree_paths: { '/r': '/w' } }, { behind: 3 });
    expect(text(document, '.task-notes > li')).toEqual(['Waits for #7 to be merged']);
    expect(() => control('Done')).toThrow();
  });

  it('says how far accepted work is, and lets it be taken out', async () => {
    const server = serve({ 'POST /tasks/t1/take-out': {} });
    await card({ status: 'committing', targets: { '/r': 'main' }, landing: { accepted_at: '', in: { '/r': { place: 2 } } } });
    expect(text(document, '.task-notes > li')).toEqual(['2nd for main']);
    await press(/^More/);
    await press('Take out');
    expect(server.calls.map((c) => c.call)).toContain('POST /tasks/t1/take-out');
  });

  it('lets a task that ran out of time go on by R, and does not begin it again', async () => {
    const server = serve({ 'POST /tasks/t1/resume': { status: 'resumed' } });
    await card({ status: 'failed', failure_category: 'timeout', session_id: 's' });
    await key(document.querySelector('[data-card-link]')!, 'r');
    expect(server.sent('POST /tasks/t1/resume')).toHaveLength(1);
    expect(server.calls.filter((c) => c.call.startsWith('PATCH'))).toEqual([]);
  });

  it('has what is used beside the budget, and marks what is used up, without a question', async () => {
    const budgeted = { budget: { minutes: 45, cost_usd: 5 }, usage: { input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 5.4 } };
    const parts = (host: ParentNode) => [...host.querySelectorAll('[title="Used of its budget"]')].map((p) => `${p.classList.contains('task-card__over') ? 'over: ' : ''}${p.textContent}`);
    const { host: works } = await card({ status: 'in_progress', worked_ms: 31.9 * 60_000, ...budgeted });
    expect(parts(works)).toEqual(['31 of 45 min', 'over: $5.40 of $5.00']);
    expect(works.querySelector('.task-notes')).toBeNull();
    const { host: over } = await card({ status: 'done', worked_ms: 31.9 * 60_000, ...budgeted });
    expect(parts(over)).toEqual([]);
    expect(text(over, '.task-card__foot')[0]).toContain('$5.40');
  });

  it('filters the board by a tag that is pressed', async () => {
    await card({ tags: ['ui', 'priority:high'] });
    expect(text(document, '.task-card__tag')).toEqual(['high', 'ui']);
    await press('high');
    expect(useBoardStore().filter).toBe('#priority:high');
  });

  it('looks up a finished task it waits for, which is not on the board any more', async () => {
    const server = serve({ 'GET /tasks/b': aTask({ id: 'b', status: 'done', archived: true }) });
    await card({ depends_on: ['b'] });
    expect(server.calls).toHaveLength(1);
    expect(text(document, '.task-notes > li')).toEqual(['What it waited for is done']);
  });
});

describe('the buttons of a card', () => {
  const buttons = (host: ParentNode) => [...host.querySelectorAll('.task-card__steps button')].map((b) => (b.classList.contains('lead') ? '*' : '') + b.textContent);

  it('are the steps of a task that is under way, the next one filled', async () => {
    expect(buttons((await card({})).host)).toEqual(['*Start', 'Plan']);
    expect(buttons((await card({ status: 'waiting', session_id: 's' })).host)).toEqual(['*Done', 'Resume', 'Test']);
    expect(buttons((await card({ status: 'failed', session_id: 's' })).host)).toEqual(['*Resume', 'Run again']);
    expect(buttons((await card({ status: 'done' })).host)).toEqual([]);
  });

  it('do not open the task', async () => {
    serve({ 'PATCH /tasks/t1': aTask({ status: 'in_progress' }) });
    useTaskStore().replace([aTask()]);
    const { router } = await card({});
    await press('Start');
    expect(router.currentRoute.value.query.task).toBeUndefined();
    expect(useTaskStore().find('t1')?.status).toBe('in_progress');
  });

  it('are followed by a menu with the rest', async () => {
    const { host } = await card({ status: 'done' });
    await press('More for “Say hello”', host);
    expect([...document.querySelectorAll('[role^="menuitem"]')].map((el) => el.textContent!.trim())).toEqual(['Archive', 'Run again', 'Delete']);
  });
});

describe('the keys on a card', () => {
  it('do what its buttons do, and nothing that is not offered', async () => {
    const server = serve({ 'PATCH /tasks/t1': aTask({ status: 'in_progress' }) });
    const { host } = await card({ status: 'in_progress' });
    await key(control('Say hello', host), 's');
    expect(server.calls).toHaveLength(0);
    const other = await card({ title: 'Wave' });
    await key(control('Wave', other.host), 's');
    expect(server.sent('PATCH /tasks/t1')).toEqual([{ status: 'in_progress' }]);
  });

  it('open the task with the space bar', async () => {
    const { host, router } = await card({});
    await key(control('Say hello', host), ' ');
    await settle();
    expect(router.currentRoute.value.query.task).toBe('t1');
  });
});

it('marks a task that has just come from a spec, once', async () => {
  useUiStore().markDispatched(['t1']);
  const { host } = await card({});
  expect(host.querySelector('.task-card--fresh')).not.toBeNull();
});
