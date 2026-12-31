// The card and the page of a task offer the same main step. Each case is one task on both.
import { beforeEach, describe, expect, it } from 'vitest';
import { defineComponent, h } from 'vue';
import { aWorkspace, control, openWorkspace, press, serve, show, stores, textsIn, windowIs } from '../../tests/page';
import { settingsWith } from '../../tests/models';
import { aTask, historyOf, onGitHub, toTask } from '../../tests/task';
import type { TaskRecord } from '../api/types';
import type { HookRun, Requirement } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import TaskPage from '../task/open/TaskPage.vue';
import TaskCard from './TaskCard.vue';

const APP = '/srv/app';
const NAME = 'Say hello';
let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});

const waits: Partial<TaskRecord> = { id: 't1', title: NAME, status: 'waiting', turns: 1, session_id: 's', worktree_paths: { [APP]: '/copy' } };

async function both(over: Partial<TaskRecord>, requirements: Requirement[] = []) {
  const store = useTaskStore();
  store.replace([aTask({ ...waits, ...over })]);
  serve({
    'GET /tasks/{id}/spans': { spans: [] }, 'GET /tasks/{id}/evidence': { requirements }, 'GET /tasks/{id}/turn-usage': [], 'GET /tasks/{id}/commits': [], 'GET /tasks/{id}/comments': { threads: [] },
    'GET /tasks/{id}/diff': { diff: '', behind_counts: {} }, 'GET /tasks/{id}/oversight': { status: 'pending' }, 'GET /tasks/{id}/pr': { repositories: [], offered: false }, 'GET /tasks/{id}/shipping': { ways: [] },
    'GET /tasks/{id}/events': historyOf([]), 'GET /previews/proposals': { programs: [] },
  });
  const task = () => store.find('t1') as TaskRecord;
  await show(defineComponent(() => () => [
    h('div', { id: 'card' }, h(TaskCard, { task: task() })),
    h(TaskPage, { task: task(), tab: 'overview' }),
  ]), { pinia });
}
const textOf = (selector: string) => textsIn(document.querySelector(selector) ?? document.createElement('p'));
/** The main step on the card, and on the page. */
const steps = () => [textOf('#card .task-card__step'), textOf('.actions__main')];
/** The buttons of the page beside its main one. */
const others = () => [...document.querySelectorAll('[aria-label="Actions"] button:not(.icon-btn, .actions__main)')].map(textsIn);
const lines = () => [...document.querySelectorAll('[aria-label="Question"], [aria-label="Open"] > li')].map(textsIn);
async function inMenu(name: string) {
  await press(name);
  const entries = [...document.querySelectorAll('[role="menuitem"]')].map(textsIn);
  await press(name);
  return entries;
}

const run = (over: Partial<HookRun>): HookRun => ({ id: 'r1', name: 'make test', kind: 'command', moment: 'done', of: 'make test', folder: APP, trees: {}, started: '2026-12-25T10:00:00Z', ended: '2026-12-25T10:01:00Z', outcome: 'failed', ...over });
const question = toTask('m1', 'Is it Find now?', { from: { kind: 'task', task: 't2' }, asks: true });
const UNPROVEN: Requirement = { given: 1, says: 'It greets', by: 'none' };

/** Each is a reason not to merge yet: the task, and its line among what is open. */
const OPEN: [string, Partial<TaskRecord>, string, Requirement[]?][] = [
  ['a merge that was stopped', { landing: { accepted_at: '', stop: { problem: 'in_the_way', text: 'week.ts has changes.' } } }, 'week.ts has changes. Retry merge'],
  ['a conflict that an agent has resolved', { landing: { accepted_at: '', stop: { problem: 'resolved', text: 'The agent also changed week.ts.' } } }, 'The agent also changed week.ts. Merge'],
  ['a pause after its turns', { alone: 5, inbox: [question] }, 'Paused after 5 turns Resume'],
  ['a failed check', { hooks: [run({})] }, 'make test Failed Fix'],
  ['a check that could not run', { hooks: [run({ outcome: 'impossible' })] }, 'make test Error Rerun'],
  ['a check that failed on the way to the branch', { hooks: [run({ moment: 'landing' })] }, 'make test Failed Fix'],
  ['a requirement without proof', { evidence: { shown: 2, not_checked: 1 } }, 'It greets Not checked Fix', [UNPROVEN]],
  ['changes without any proof', { evidence: { nothing: true } }, 'Changes Not checked Fix'],
  ['a question', { result: 'There are two ways.\n\nShall I keep the old file?' }, 'Shall I keep the old file? Reply'],
];
const DONE: [string, Partial<TaskRecord>][] = [
  ['nothing to settle', { result: 'It says hello.', evidence: { shown: 3 }, hooks: [run({ outcome: 'passed' })] }],
  ['turns left', { alone: 4, inbox: [question] }],
  ['an answer to wait for', { asked: [{ id: 'm2', task: 't2', name: 'Rename it', asked: '' }] }],
];

describe('the main step of work that waits', () => {
  beforeEach(() => openWorkspace('one', [APP]));

  it.each(OPEN)('is none with %s, on the card and on the page', async (_, over, line, requirements) => {
    await both(over, requirements);
    expect(steps()).toEqual(['', '']);
    expect(lines()).toEqual([line]);
    expect(await inMenu(`More for “${NAME}”`)).toContain('Merge');
    // What settles it has its button there and not a second time.
    expect(others().filter((name) => line.endsWith(name))).toEqual([]);
    // To merge all the same is one press away, also where it was stopped.
    expect(others().filter((name) => name === 'Merge')).toHaveLength(/merge$/i.test(line) ? 0 : 1);
  });

  it.each(DONE)('is the merge with %s, on both', async (_, over) => {
    await both(over);
    expect(steps()).toEqual(['Merge', 'Merge']);
  });

  it.each([
    ['Resume', { failure_category: 'timeout' }],
    ['', { failure_category: 'timeout', session_id: null }],
    ['Allow…', { held_hooks: { moment: 'landing', folder: APP }, landing: { accepted_at: '', stop: { problem: 'hooks', text: 'app has hooks.' } } }],
    ['', onGitHub(7)],
  ] as [string, Partial<TaskRecord>][])('is “%s” on both where something comes before the merge', async (step, over) => {
    await both(over);
    expect(steps()).toEqual([step, step]);
  });

  it('is none on a phone either, where the page has the merge in its menu', async () => {
    windowIs(390);
    await both(OPEN[0]![1]);
    expect([...document.querySelectorAll('#card .task-card__step')].map(textsIn), 'the changes can be looked at').toEqual(['Changes']);
    expect(steps()[1]).toBe('');
    expect(control('Retry merge')).toBeTruthy();
    expect(await inMenu('More actions')).toContain('Merge');
  });
});

describe('where the workspace opens pull requests', () => {
  const pull = { id: 'P7', number: 7, url: '' };
  beforeEach(() => {
    const { workspace } = aWorkspace('one', [APP]);
    openWorkspace('one', [APP], { workspace: { ...workspace, shipping: { ...workspace.shipping, land: 'pull' } } });
  });

  it.each([
    ['Create pull request', {}],
    ['Update pull request', { pulls: { [APP]: pull } }],
  ])('the main step is “%s” on both', async (step, over) => {
    await both(over);
    expect(steps()).toEqual([step, step]);
  });

  it('it is in the menus once that was stopped', async () => {
    await both({ landing: { accepted_at: '', stop: { problem: 'host', text: 'GitHub is not connected.' } } });
    expect([steps(), lines()]).toEqual([['', ''], ['GitHub is not connected. Retry']]);
    expect(await inMenu(`More for “${NAME}”`)).toContain('Create pull request');
    expect(await inMenu('More actions')).toContain('Create pull request');
  });
});
