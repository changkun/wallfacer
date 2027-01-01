import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';
import type { Task } from '../api/types';
import type { HookRun } from '../api/types.gen';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import { aWorkspace, openWorkspace, Refusal, serve, settle, show, stores } from '../../tests/page';
import { underRules } from '../../tests/rules';
import { aTask, onGitHub } from '../../tests/task';
import { useTaskActions, type TaskAction } from './actions';

let actions: ReturnType<typeof useTaskActions>;
let tasks: ReturnType<typeof useTaskStore>;
let dialog: ReturnType<typeof useDialogStore>;
let router: Awaited<ReturnType<typeof show>>['router'];
const toasts = () => useToastStore().toasts.map((t) => `${t.kind}: ${t.message}`);

beforeEach(async () => {
  const pinia = stores();
  tasks = useTaskStore();
  dialog = useDialogStore();
  ({ router } = await show(defineComponent({ setup() { actions = useTaskActions(); return () => h('div'); } }), { pinia }));
});

const copy = { worktree_paths: { '/repo': '/tmp/copy' } };
const offered = (over: Partial<Task>) => actions.offered(aTask(over)).join(' ');

const aLanding = { at: '2026-12-25T10:00:00Z', commits: { '/code/tally': 'c1' } };

describe('what a task offers', () => {
  it('is what the server accepts in that state', () => {
    expect(offered({ status: 'backlog' })).toBe('start plan edit top delete');
    expect(offered({ status: 'backlog', queued_at: '2026-12-25T10:00:00Z' })).toBe('unqueue plan edit top delete');
    expect(offered({ status: 'in_progress', ...copy })).toBe('stop cancel delete');
    expect(offered({ status: 'in_progress', failure_category: 'stopped', ...copy })).toBe('cancel delete');
    expect(offered({ status: 'committing', ...copy })).toBe('take-out');
    expect(offered({ status: 'committing', landing: { accepted_at: '', step: 'publish' }, ...copy })).toBe('');
    expect(offered({ status: 'waiting', session_id: 's', ...copy })).toBe('done resume review sync cancel delete');
    expect(offered({ status: 'waiting' })).toBe('done cancel delete');
    expect(offered({ ...onGitHub(7), session_id: 's', ...copy })).toBe('resume review sync cancel delete');
    expect(offered({ ...onGitHub(7), landing: { accepted_at: '', on_host: true, stop: { problem: 'closed', text: '' } } })).toBe('done cancel delete');
    expect(offered({ status: 'failed', session_id: 's', ...copy })).toBe('resume retry to-backlog sync cancel delete');
    expect(offered({ status: 'failed' })).toBe('retry to-backlog cancel delete');
    // One that syncs its branch itself does that when it is merged.
    const syncs = { folder: '/repo', branch: 'main', commit: 'c1', onto: 'refs/remotes/origin/main' };
    expect(offered({ status: 'waiting', session_id: 's', syncs, ...copy })).toBe('done resume review cancel delete');
    expect(offered({ status: 'failed', session_id: 's', syncs, ...copy })).toBe('resume retry to-backlog cancel delete');
    expect(offered({ status: 'done', session_id: 's' })).toBe('archive retry to-backlog delete');
    expect(offered({ status: 'done', commit_hashes: { '/repo': 'c1' } })).toBe('archive take-back retry to-backlog delete');
    expect(offered({ status: 'cancelled', commit_hashes: { '/repo': 'c1' } })).toBe('retry to-backlog archive delete');
    // It was done, went on and was given up then.
    expect(offered({ status: 'cancelled', merges: [aLanding] })).toBe('retry to-backlog archive take-back delete');
    expect(offered({ status: 'waiting', merges: [aLanding] })).toBe('done cancel delete');
    expect(offered({ status: 'done', archived: true })).toBe('unarchive delete');
    expect(offered({ kind: 'routine', routine_enabled: true })).toBe('run-now pause edit top delete');
    expect(offered({ kind: 'routine' })).toBe('run-now unpause edit top delete');
    expect(actions.offered({ ...aTask({ status: 'done' }), deleted_at: '2026-12-25T10:00:00Z' })).toEqual(['restore']);
  });

  it('is nothing about the whole of a task while a part of it is open', () => {
    const open = { session_id: 's', ...copy, parts: { all: 3, done: 2 } as Task['parts'] };
    expect(offered({ status: 'waiting', ...open })).toBe('resume cancel delete');
    expect(actions.main(aTask({ status: 'waiting', ...open }))).toBeNull();
    expect(offered({ status: 'waiting', failure_category: 'stopped', ...open })).toBe('resume cancel delete');
    expect(offered({ status: 'failed', ...open })).toBe('resume retry to-backlog cancel delete');
    expect(offered({ status: 'failed', ...open, parts: { all: 3, done: 1, going: 1 } as Task['parts'] })).toBe('resume stop retry to-backlog cancel delete');
    expect(offered({ status: 'waiting', ...open, parts: { all: 3, done: 3 } as Task['parts'] })).toBe('done resume review sync cancel delete');
  });

  it('is only to stop a part, as long as it is not over or merged', () => {
    const ofPart = (status: Task['status']) => offered({ kind: 'part', status, session_id: 's', ...copy });
    for (const status of ['backlog', 'in_progress', 'waiting', 'failed'] as const) expect(ofPart(status)).toBe('stop-part');
    for (const status of ['committing', 'done', 'cancelled'] as const) expect(ofPart(status)).toBe('');
  });

  it('goes on first of all where its agent was ended in the middle of the work', () => {
    const waits = { status: 'waiting', session_id: 's', failure_category: 'silent' } as const;
    expect(offered(waits)).toBe('resume done cancel delete');
    // Without a conversation to go on with, it is still not finished.
    expect(actions.main(aTask({ ...waits, session_id: null }))).toBeNull();
    // It stopped at a limit of an earlier version.
    expect(offered({ ...waits, failure_category: 'budget_exceeded' })).toBe('resume done cancel delete');
    expect(offered({ ...waits, status: 'failed', failure_category: 'timeout' })).toBe('resume retry to-backlog cancel delete');
    for (const failure_category of ['stopped', 'interrupted'] as const) expect(actions.main(aTask({ ...waits, failure_category }))).toBe('resume');
    // The work was there before the review that was stopped.
    const steps = [{ agent: 'impl', turn: 1, started: '' }, { agent: 'hook-review', turn: 2, started: '' }];
    expect(actions.main(aTask({ ...waits, failure_category: 'stopped', steps }))).toBe('done');
  });

  it('has no step before the others for work that was refused, until the agent has gone on with it', () => {
    const run = (over: Partial<HookRun>) => ({ id: 'r', name: 'make test', kind: 'command', moment: 'done', of: 'make test', folder: '', trees: {}, started: '', ended: '2026-12-29T10:00:00Z', outcome: 'failed', ...over }) as HookRun;
    const waits = (hook: Partial<HookRun>, over: Partial<Task> = {}): Partial<Task> => ({ status: 'waiting', session_id: 's', hooks: [run({ outcome: 'passed' }), run(hook)], ...over });
    const main = (over: Partial<Task>) => actions.main(aTask(over));
    const LANDING = { moment: 'landing' } as const;
    for (const hook of [{}, LANDING, { ...LANDING, kind: 'review' } as const]) {
      expect(main(waits(hook))).toBeNull();
      expect(offered(waits(hook))).toBe('resume done cancel delete');
    }
    expect(offered(waits({}, { session_id: null }))).toBe('done cancel delete');
    for (const hook of [{ outcome: 'passed' }, { outcome: 'stopped' }, { moment: 'made' }] as const) expect(main(waits(hook))).toBe('done');
    const steps = [{ agent: 'impl', turn: 2, started: '2026-12-29T11:00:00Z', outcome: 'done' as const }];
    for (const hook of [LANDING, { ...LANDING, kind: 'review' } as const]) expect(main(waits(hook, { steps }))).toBe('done');
    expect(main(waits({}, { held_hooks: { moment: 'landing', folder: '/srv/app' } }))).toBe('hooks');
  });

  it('has no step before the others for work that leaves something open', () => {
    const waits = (over: Partial<Task>) => aTask({ status: 'waiting', session_id: 's', ...over });
    const open: Partial<Task>[] = [
      { evidence: { not_checked: 1, shown: 4 } }, { evidence: { nothing: true } }, { result: 'It prints the week.\n\nShall I leave the running one out?' },
      { hooks: [{ id: 'r', name: 'make lint', kind: 'command', moment: 'done', of: 'make lint', folder: '', trees: {}, started: '', outcome: 'impossible' }] },
    ];
    for (const over of open) {
      expect(actions.main(waits(over))).toBeNull();
      expect(actions.offered(waits(over))[0]).toBe('done');
    }
    expect(actions.main(waits({ evidence: { shown: 5 }, result: 'Is it fast?\n\nIt takes 40 ms.' }))).toBe('done');
    expect(actions.main(waits({ ...open[2], asked: [{ id: 'm', task: 't2', asked: '' }] }))).toBe('done'); // it has asked another task
    expect(actions.main(waits({ ...open[2], failure_category: 'timeout' }))).toBe('resume');
  });

  it('is called what becomes of it: work without a changed file has nothing to merge', () => {
    const called = (over: Partial<Task>) => { const { label, merges } = actions.named(aTask({ status: 'waiting', ...over }), 'done'); return [label, merges]; };
    expect([called({}), called({ unchanged: true })]).toEqual([['Merge', true], ['Done', undefined]]);
    expect(actions.acceptAgain(aTask({ status: 'waiting', unchanged: true }), { problem: 'hook', text: '' } as never).label).toBe('Retry');
  });

  it('can be closed on its card without a changed file, also when its agent ends with a question', () => {
    const onCard = (over: Partial<Task>) => actions.onCard(aTask({ status: 'waiting', session_id: 's', ...over }));
    const asks = { result: 'Hello!\n\nWhat would you like to work on?' };
    expect([onCard(asks), onCard({ ...asks, unchanged: true }), onCard({ unchanged: true })]).toEqual([null, 'done', 'done']);
    expect(onCard({ ...asks, unchanged: true, failure_category: 'timeout' })).toBe('resume');
    expect(onCard({ ...onGitHub(7), unchanged: true })).toBeNull();
    expect(onCard({ status: 'done', unchanged: true })).toBeNull();
  });

  it('has one step that moves it forward, and none once it is over', () => {
    const main = (over: Partial<Task>) => actions.main(aTask(over));
    expect(main({ status: 'backlog' })).toBe('start');
    expect(main({ status: 'waiting' })).toBe('done');
    expect(main({ status: 'failed', session_id: 's' })).toBe('resume');
    expect(main({ status: 'failed' })).toBe('retry');
    for (const over of [{ status: 'done' }, { status: 'cancelled' }, { status: 'in_progress' }, onGitHub(7), { archived: true }, { kind: 'routine' }] as const) {
      expect(main(over)).toBeNull();
    }
  });
});

it('has the hooks that a task waits for read first, and nothing judged before its agent has begun', () => {
  const held = (moment: 'made' | 'landing', more: Partial<Task> = {}) => actions.offered(aTask({ status: 'waiting', held_hooks: { moment, folder: '/srv/app' }, ...more })).join(' ');
  expect(held('made')).toBe('hooks cancel delete');
  expect(held('landing', { session_id: 's' })).toBe('hooks done resume cancel delete');
});

it('has the hooks for after a merge read first', () => {
  const held = aTask({ status: 'done', held_hooks: { moment: 'landed', folder: '/srv/app' } });
  expect([actions.offered(held)[0], actions.main(held), actions.offered(aTask({ status: 'done' }))[0]]).toEqual(['hooks', 'hooks', 'archive']);
});

describe('doing it', () => {
  /** Runs it, and answers the question that comes, if any. */
  async function run(task: Task, what: TaskAction, answer?: boolean, typed?: string) {
    const running = actions.run(task, what);
    await settle();
    const question = dialog.active?.message;
    if (typed !== undefined) dialog.setPromptValue(typed);
    if (answer) dialog.accept();
    else dialog.dismiss();
    return { done: await running, question };
  }

  it('has the work reviewed as the workspace has it, or in another way that is chosen', async () => {
    const { workspace } = aWorkspace('one', ['/repo']);
    const task = aTask({ id: 'a', status: 'waiting', ...copy });
    const others = () => actions.otherReviews(task).map((m) => m.label);
    const server = serve({ 'POST /tasks/a/hooks': { status: 'running' } });
    openWorkspace('one', ['/repo'], { workspace });
    expect(others()).toEqual(['Consensus', 'Debate']);
    await run(task, 'review');
    openWorkspace('one', ['/repo'], { workspace: { ...workspace, hooks: { landing: [{ run: 'make check' }, { review: 'consensus' }] } } });
    expect(others()).toEqual(['One', 'Debate']);
    await run(task, 'review');
    await actions.run(task, 'review', { review: 'debate' });
    openWorkspace('one', ['/repo'], { workspace: { ...workspace, hooks_of: { '/repo': { landing: [{ review: 'debate' }] } } } });
    await run(task, 'review');
    expect(server.sent('POST /tasks/a/hooks')).toEqual([{ review: 'one' }, { review: 'consensus' }, { review: 'debate' }, { review: 'debate' }]);
  });

  it('leads to the hooks that a task waits for', async () => {
    openWorkspace('one', ['/srv/app']);
    await run(aTask({ status: 'waiting', held_hooks: { moment: 'done', folder: '/srv/app' } }), 'hooks');
    expect([router.currentRoute.value.path, router.currentRoute.value.query]).toEqual(['/settings', { tab: 'hooks', repository: '/srv/app' }]);
  });

  it('starts a task and shows it at once', async () => {
    const task = aTask({ id: 'a' });
    tasks.replace([task]);
    const server = serve({ 'PATCH /tasks/a': aTask({ id: 'a', status: 'in_progress' }) });
    expect(await run(task, 'start')).toEqual({ done: true, question: undefined });
    expect(server.sent('PATCH /tasks/a')).toEqual([{ status: 'in_progress' }]);
    expect(tasks.find('a')?.status).toBe('in_progress');
  });

  it('runs a task again that is over, or puts it back so that it can be changed first', async () => {
    const task = aTask({ id: 'a', title: 'Ship', status: 'failed', depends_on: ['b'] });
    tasks.replace([task, aTask({ id: 'b', title: 'Build', status: 'waiting' })]);
    const server = serve({ 'PATCH /tasks/a': (body: { status: Task['status'] }) => ({ ...task, status: body.status }) });
    expect(await run(task, 'retry', false)).toEqual({ done: false, question: '“Ship” is blocked by unfinished tasks: “Build”.' });
    expect((await run(task, 'retry', true)).done).toBe(true);
    expect(tasks.find('a')?.status).toBe('in_progress');
    expect(await run(task, 'to-backlog')).toEqual({ done: true, question: undefined });
    expect(server.sent('PATCH /tasks/a')).toEqual([{ status: 'in_progress' }, { status: 'backlog' }]);
  });

  it('asks before it starts a task whose dependencies are not done, and looks up those off the board', async () => {
    const task = aTask({ id: 'a', title: 'Ship', depends_on: ['b', 'old'] });
    tasks.replace([task, aTask({ id: 'b', title: 'Build', status: 'waiting' })]);
    const server = serve({
      'GET /tasks/old': aTask({ id: 'old', title: 'Old', status: 'done', archived: true }),
      'PATCH /tasks/a': aTask({ id: 'a', status: 'in_progress' }),
    });
    expect(await run(task, 'start', false)).toEqual({ done: false, question: '“Ship” is blocked by unfinished tasks: “Build”.' });
    expect(server.sent('PATCH /tasks/a')).toEqual([]);
    expect((await run(task, 'start', true)).done).toBe(true);
  });

  it('takes a task out of the queue of those that start next', async () => {
    const server = serve({ 'PATCH /tasks/a': aTask({ id: 'a' }) });
    expect(await run(aTask({ id: 'a', queued_at: '2026-12-25T10:00:00Z' }), 'unqueue')).toEqual({ done: true, question: undefined });
    expect(server.sent('PATCH /tasks/a')).toEqual([{ status: 'backlog' }]);
  });

  it('says why nothing happened', async () => {
    serve({ 'PATCH /tasks/a': new Refusal(409, 'Five tasks run already.') });
    expect((await run(aTask({ id: 'a' }), 'start')).done).toBe(false);
    expect(toasts()).toEqual(['error: The task was not started. Five tasks run already.']);
  });

  it('does one thing with a task at a time', async () => {
    const server = serve({ 'POST /tasks/a/done': {} });
    const task = aTask({ id: 'a', status: 'waiting' });
    await Promise.all([actions.run(task, 'done'), actions.run(task, 'done')]);
    expect(server.calls).toHaveLength(1);
  });

  it('accepts work at once, and asks for the commit message only when no agent could write one', async () => {
    const server = serve({ 'POST /tasks/a/done': {} });
    expect(await run(aTask({ id: 'a', status: 'waiting' }), 'done')).toEqual({ done: true, question: undefined });
    const stopped = aTask({ id: 'a', status: 'waiting', landing: { accepted_at: '', stop: { problem: 'message', text: 'No agent could write the message.' } } });
    expect((await run(stopped, 'done', true, ' app: greet ')).question).toContain('Leave empty to try again.');
    await run(stopped, 'done', true, '');
    expect((await run(stopped, 'done', false)).done).toBe(false);
    expect(server.sent('POST /tasks/a/done')).toEqual([{}, { message: 'app: greet' }, { message: '' }]);
  });

  describe('under a rule of the organization', () => {
    const work = { status: 'waiting', worktree_paths: { '/code/tally': '/tmp/copy' } } as const;
    const against = (rule: string, excusable = true, why?: string) => new Refusal(409, 'A rule is against it.', 'rule', { rule, excusable, ...(why && { why }) });
    /** The server refuses until each of these rules has an excuse. */
    const until = (...rules: string[]) => (body: unknown) => {
      const said = (body as { anyway?: { rule: string }[] }).anyway?.map((a) => a.rule) ?? [];
      const next = rules.find((r) => !said.includes(r));
      return next ? against(next, true, `The rule ${next} is against it.`) : {};
    };
    /** Runs it and answers one question after the other. */
    async function through(task: Task, what: TaskAction, ...typed: (string | null)[]) {
      const running = actions.run(task, what);
      const questions: string[] = [];
      for (const text of typed) {
        await settle();
        questions.push(`${dialog.active?.title} ${dialog.active?.message.split('\n')[0]}`);
        if (text === null) { dialog.dismiss(); continue; }
        dialog.setPromptValue(text);
        dialog.accept();
      }
      return { done: await running, questions };
    }

    it('goes through with the reason, for each rule that is against it', async () => {
      const server = serve({ 'POST /tasks/a/done': until('review', 'land') });
      expect(await through(aTask({ id: 'a', ...work }), 'done', 'one word', 'it is urgent')).toEqual({
        done: true, questions: ['Bypass rule? The rule review is against it.', 'Bypass rule? The rule land is against it.'],
      });
      expect(server.sent('POST /tasks/a/done')).toEqual([
        {}, { anyway: [{ rule: 'review', reason: 'one word' }] }, { anyway: [{ rule: 'review', reason: 'one word' }, { rule: 'land', reason: 'it is urgent' }] },
      ]);
      expect(toasts()).toEqual([]);
    });

    it('ends without a word when the person does not go on', async () => {
      const server = serve({ 'POST /tasks/a/done': until('review') });
      expect((await through(aTask({ id: 'a', ...work }), 'done', null)).done).toBe(false);
      expect(server.calls).toHaveLength(1);
      expect(toasts()).toEqual([]);
    });

    it('asks nothing where there is no exception', async () => {
      serve({ 'POST /tasks/a/done': against('review', false) });
      expect((await run(aTask({ id: 'a', ...work }), 'done')).question).toBeUndefined();
      expect(toasts()).toEqual(['error: The task was not changed. A rule is against it.']);
    });

    it('lands work as the workspace has chosen, where the rule has another way', async () => {
      const server = serve({ 'POST /tasks/a/done': {} });
      const task = aTask({ id: 'a', ...work });
      const land = () => actions.offered(task).includes('land');
      expect(land()).toBe(false);
      underRules({ land: 'pull' }, { lands: { '/code/web': 'pull' } });
      expect(land()).toBe(false);
      underRules({ land: 'pull', firm: ['land'] }, { lands: { '/code/tally': 'pull' } });
      expect(land()).toBe(false);
      underRules({ land: 'pull', review: 'person' }, { lands: { '/code/tally': 'pull' } });
      expect(land()).toBe(false);
      underRules({ land: 'pull' }, { lands: { '/code/tally': 'pull' } });
      expect(land()).toBe(true);
      expect(await through(task, 'land', null)).toEqual({ done: false, questions: ['Bypass rule? In Acme, changes are merged by pull request.'] });
      expect((await through(task, 'land', 'the site is down')).done).toBe(true);
      expect(server.sent('POST /tasks/a/done')).toEqual([{ anyway: [{ rule: 'land', reason: 'the site is down' }] }]);
    });
  });

  it('stops the agent, and has the task wait with its changes', async () => {
    const server = serve({ 'POST /tasks/a/stop': { status: 'stopping' } });
    expect(await run(aTask({ id: 'a', status: 'in_progress', ...copy }), 'stop')).toEqual({ done: true, question: undefined });
    expect(server.sent('POST /tasks/a/stop')).toEqual([{ wait: true }]);
  });

  it('asks before it stops a part, whose changes are lost', async () => {
    const server = serve({ 'POST /tasks/a/stop': { status: 'stopping' } });
    const part = aTask({ id: 'a', kind: 'part', title: 'parse', status: 'in_progress', ...copy });
    expect(await run(part, 'stop-part', false)).toEqual({ done: false, question: expect.stringContaining('The agent’s changes for “parse” will be discarded.') });
    expect(server.calls).toEqual([]);
    expect((await run(part, 'stop-part', true)).done).toBe(true);
    expect(server.sent('POST /tasks/a/stop')).toEqual([{ wait: true }]);
  });

  it('takes a task out of the line', async () => {
    const server = serve({ 'POST /tasks/a/take-out': {} });
    expect(await run(aTask({ id: 'a', status: 'committing' }), 'take-out')).toEqual({ done: true, question: undefined });
    expect(server.sent('POST /tasks/a/take-out')).toHaveLength(1);
  });

  it('takes work back that has landed, and once only', async () => {
    const landed = aTask({ id: 'a', title: 'Ship', status: 'done', commit_hashes: { '/code/tally': 'c1' } });
    tasks.replace([landed]);
    let status: Task['status'] = 'committing';
    const server = serve({ 'POST /tasks/a/take-back': () => aTask({ id: 'b', title: 'Revert “Ship”', takes_back: 'a', status }) });
    expect((await run(landed, 'take-back', false)).question).toContain('A new task reverts the changes of “Ship” in tally');
    expect(server.calls).toEqual([]);
    expect(actions.offered(landed)).toContain('take-back');
    expect((await run(landed, 'take-back', true)).done).toBe(true);
    expect(toasts()).toEqual(['success: Reverting “Ship”.']);
    expect(actions.offered(landed)).not.toContain('take-back');
    // It is back, once the other work was taken back in turn.
    tasks.put(aTask({ id: 'b', takes_back: 'a', status: 'done' }));
    expect(actions.offered(landed)).not.toContain('take-back');
    tasks.put(aTask({ id: 'c', takes_back: 'b', status: 'done' }));
    expect(actions.offered(landed)).toContain('take-back');

    status = 'in_progress';
    await run(landed, 'take-back', true);
    expect(toasts().at(-1)).toBe('success: Later work changed the same files, so an agent is reverting “Ship”.');
  });

  it('takes back what has landed after that again', async () => {
    const again = aTask({ id: 'a', title: 'Ship', status: 'done', commit_hashes: { '/code/tally': 'c3' }, merges: [aLanding, { ...aLanding, at: '2026-12-25T12:00:00Z' }] });
    const back = (more: Partial<Task>) => tasks.replace([again, aTask({ id: 'b', takes_back: 'a', status: 'done', ...more })]);
    back({ created_at: '2026-12-25T11:00:00Z' });
    expect(actions.offered(again)).toContain('take-back');
    back({ created_at: '2026-12-25T11:00:00Z', status: 'in_progress' });
    expect(actions.offered(again)).not.toContain('take-back');
    back({ created_at: '2026-12-25T13:00:00Z' });
    expect(actions.offered(again)).not.toContain('take-back');
    // Each repository is named once.
    const both = aTask({ ...again, commit_hashes: { '/code/web': 'w1' } });
    expect((await run(both, 'take-back', false)).question).toContain('in tally and web. Later changes are kept');
  });

  it('asks before the changes of an agent are lost', async () => {
    serve({ 'PATCH /tasks/a': aTask({ id: 'a', status: 'cancelled' }), 'DELETE /tasks/a': null });
    const working = aTask({ id: 'a', title: 'Ship', status: 'waiting', ...copy });
    expect((await run(working, 'cancel', false)).question).toContain('The agent’s changes for “Ship” will be discarded.');
    expect((await run(working, 'delete', false)).question).toContain('moves to the trash');
    expect((await run(aTask({ id: 'a' }), 'delete')).question).toBeUndefined();
    const onHost = aTask({ id: 'a', title: 'Ship', ...onGitHub(7), ...copy });
    expect((await run(onHost, 'cancel', false)).question).toContain('will be discarded. Its pull request #7 stays open on GitHub.');
    expect((await run({ ...onHost, ...onGitHub(7, 9) }, 'delete', false)).question).toContain('Its pull requests #7 and #9 stay open on GitHub.');
  });

  it('takes an archived or a deleted task back', async () => {
    const task = aTask({ id: 'a', title: 'Ship', status: 'done' });
    tasks.replace([task]);
    const server = serve({
      'PATCH /tasks/a': (body: { archived?: boolean }) => ({ ...task, archived: !!body.archived }),
      'DELETE /tasks/a': null,
    });
    await run(task, 'archive');
    expect(tasks.tasks).toEqual([]);
    await run(task, 'delete');
    expect(toasts()).toEqual(['success: “Ship” was archived.', 'success: “Ship” was moved to the trash.']);
    for (const toast of [...useToastStore().toasts]) toast.action!.run();
    await vi.waitFor(() => expect(server.sent('PATCH /tasks/a')).toEqual([{ archived: true }, { archived: false }, { deleted: false }]));
    await settle();
    expect(tasks.tasks.map((t) => t.id)).toEqual(['a']);
  });
});
