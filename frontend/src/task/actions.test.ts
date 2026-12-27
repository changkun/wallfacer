import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';
import type { ServerConfig, Task } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import { Refusal, serve, settle, show, stores } from '../../tests/page';
import { underRules } from '../../tests/rules';
import { aTask, onGitHub } from '../../tests/task';
import { actionsFor, mainActionFor, useTaskActions, type TaskAction } from './actions';

const copy = { worktree_paths: { '/repo': '/tmp/copy' } };
const offered = (over: Partial<Task>) => actionsFor(aTask(over)).join(' ');

const aLanding = { at: '2026-12-25T10:00:00Z', commits: { '/code/tally': 'c1' } };

describe('what a task offers', () => {
  it('is what the server accepts in that state', () => {
    expect(offered({ status: 'backlog' })).toBe('start plan edit delete');
    expect(offered({ status: 'in_progress', ...copy })).toBe('cancel delete');
    expect(offered({ status: 'committing', ...copy })).toBe('take-out');
    expect(offered({ status: 'committing', landing: { accepted_at: '', step: 'publish' }, ...copy })).toBe('');
    expect(offered({ status: 'waiting', session_id: 's', ...copy })).toBe('done land resume test review sync cancel delete');
    expect(offered({ status: 'waiting' })).toBe('done land test cancel delete');
    expect(offered({ ...onGitHub(7), session_id: 's', ...copy })).toBe('resume test review sync cancel delete');
    expect(offered({ ...onGitHub(7), landing: { accepted_at: '', on_host: true, stop: { problem: 'closed', text: '' } } })).toBe('done land test cancel delete');
    expect(offered({ status: 'failed', session_id: 's', ...copy })).toBe('resume retry sync cancel delete');
    expect(offered({ status: 'failed' })).toBe('retry cancel delete');
    expect(offered({ status: 'done', session_id: 's' })).toBe('archive retry delete');
    expect(offered({ status: 'done', commit_hashes: { '/repo': 'c1' } })).toBe('archive take-back retry delete');
    expect(offered({ status: 'cancelled', commit_hashes: { '/repo': 'c1' } })).toBe('retry archive delete');
    // It was done, went on and was given up then.
    expect(offered({ status: 'cancelled', merges: [aLanding] })).toBe('retry archive take-back delete');
    expect(offered({ status: 'waiting', merges: [aLanding] })).toBe('done land test cancel delete');
    expect(offered({ status: 'done', archived: true })).toBe('unarchive delete');
    expect(offered({ kind: 'routine' })).toBe('delete');
    expect(actionsFor({ ...aTask({ status: 'done' }), deleted_at: '2026-12-25T10:00:00Z' })).toEqual(['restore']);
  });

  it('asks for a higher limit where the task has stopped at one, since it could not go on without', () => {
    const [spent, late] = [{ status: 'waiting', session_id: 's', stop_reason: 'budget_exceeded' }, { status: 'failed', session_id: 's', failure_category: 'timeout' }] as const;
    expect(offered(spent)).toBe('limits done land test review cancel delete');
    expect(mainActionFor(aTask(spent))).toBe('limits');
    expect(offered(late)).toBe('limits retry cancel delete');
    expect(mainActionFor(aTask(late))).toBe('limits');
    expect(offered({ ...late, session_id: null })).toBe('retry cancel delete');
  });

  it('goes on first of all where a rule holds the task', () => {
    const held = { status: 'waiting', held: { rule: 'month_cost', text: 'Too much.' } } as const;
    expect(offered(held)).toBe('resume done land test cancel delete');
    expect(mainActionFor(aTask({ ...held, session_id: 's' }))).toBe('resume');
  });

  it('has one step that moves it forward, and none once it is over', () => {
    const main = (over: Partial<Task>) => mainActionFor(aTask(over));
    expect(main({ status: 'backlog' })).toBe('start');
    expect(main({ status: 'waiting' })).toBe('done');
    expect(main({ status: 'failed', session_id: 's' })).toBe('resume');
    expect(main({ status: 'failed' })).toBe('retry');
    for (const over of [{ status: 'done' }, { status: 'cancelled' }, { status: 'in_progress' }, onGitHub(7), { archived: true }, { kind: 'routine' }] as const) {
      expect(main(over)).toBeNull();
    }
  });
});

describe('doing it', () => {
  let actions: ReturnType<typeof useTaskActions>;
  let tasks: ReturnType<typeof useTaskStore>;
  let dialog: ReturnType<typeof useDialogStore>;
  const toasts = () => useToastStore().toasts.map((t) => `${t.kind}: ${t.message}`);

  beforeEach(async () => {
    const pinia = stores();
    tasks = useTaskStore();
    dialog = useDialogStore();
    await show(defineComponent({ setup() { actions = useTaskActions(); return () => h('div'); } }), { pinia });
  });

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

  it('leaves out a review on a computer that cannot run one', () => {
    const waiting = aTask({ status: 'waiting', session_id: 's' });
    expect(actions.offered(waiting)).toContain('review');
    useConfigStore().server = { review_supported: false } as ServerConfig;
    expect(actions.offered(waiting)).toEqual(['done', 'resume', 'test', 'cancel', 'delete']);
  });

  it('starts a task and shows it at once', async () => {
    const task = aTask({ id: 'a' });
    tasks.replace([task]);
    const server = serve({ 'PATCH /tasks/a': aTask({ id: 'a', status: 'in_progress' }) });
    expect(await run(task, 'start')).toEqual({ done: true, question: undefined });
    expect(server.sent('PATCH /tasks/a')).toEqual([{ status: 'in_progress' }]);
    expect(tasks.find('a')?.status).toBe('in_progress');
  });

  it('asks before it starts a task whose dependencies are not done, and looks up those off the board', async () => {
    const task = aTask({ id: 'a', title: 'Ship', depends_on: ['b', 'old'] });
    tasks.replace([task, aTask({ id: 'b', title: 'Build', status: 'waiting' })]);
    const server = serve({
      'GET /tasks/old': aTask({ id: 'old', title: 'Old', status: 'done', archived: true }),
      'PATCH /tasks/a': aTask({ id: 'a', status: 'in_progress' }),
    });
    expect(await run(task, 'start', false)).toEqual({ done: false, question: '“Ship” waits for work that is not done: “Build”.' });
    expect(server.sent('PATCH /tasks/a')).toEqual([]);
    expect((await run(task, 'start', true)).done).toBe(true);
  });

  it('says why nothing happened', async () => {
    serve({ 'PATCH /tasks/a': new Refusal(409, 'Five tasks run already.') });
    expect((await run(aTask({ id: 'a' }), 'start')).done).toBe(false);
    expect(toasts()).toEqual(['error: Nothing was changed. Five tasks run already.']);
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
    expect((await run(stopped, 'done', true, ' app: greet ')).question).toContain('Leave it empty to let an agent try again.');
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
      const server = serve({ 'POST /tasks/a/resume': until('task_cost', 'month_cost'), 'POST /tasks/a/done': until('review') });
      expect(await through(aTask({ id: 'a', ...work, session_id: 's' }), 'resume', 'nearly done', 'it is urgent')).toEqual({
        done: true, questions: ['Do it anyway? The rule task_cost is against it.', 'Do it anyway? The rule month_cost is against it.'],
      });
      expect(server.sent('POST /tasks/a/resume').at(-1)).toEqual({ anyway: [{ rule: 'task_cost', reason: 'nearly done' }, { rule: 'month_cost', reason: 'it is urgent' }] });
      await through(aTask({ id: 'a', ...work }), 'done', 'one word');
      expect(server.sent('POST /tasks/a/done')).toEqual([{}, { anyway: [{ rule: 'review', reason: 'one word' }] }]);
      expect(toasts()).toEqual([]);
    });

    it('starts a task from the backlog in the same way', async () => {
      const task = aTask({ id: 'a' });
      const server = serve({ 'PATCH /tasks/a': until('month_cost') });
      expect((await through(task, 'start', 'it is urgent')).done).toBe(true);
      expect(server.sent('PATCH /tasks/a').at(-1)).toEqual({ status: 'in_progress', anyway: [{ rule: 'month_cost', reason: 'it is urgent' }] });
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
      expect(toasts()).toEqual(['error: Nothing was changed. A rule is against it.']);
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
      expect(await through(task, 'land', null)).toEqual({ done: false, questions: ['Land it as the workspace has chosen? In Acme work lands by a pull request.'] });
      expect((await through(task, 'land', 'the site is down')).done).toBe(true);
      expect(server.sent('POST /tasks/a/done')).toEqual([{ anyway: [{ rule: 'land', reason: 'the site is down' }] }]);
    });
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
    const server = serve({ 'POST /tasks/a/take-back': () => aTask({ id: 'b', title: 'Take back: Ship', takes_back: 'a', status }) });
    expect((await run(landed, 'take-back', false)).question).toContain('A new task undoes what “Ship” has changed in tally');
    expect(server.calls).toEqual([]);
    expect(actions.offered(landed)).toContain('take-back');
    expect((await run(landed, 'take-back', true)).done).toBe(true);
    expect(toasts()).toEqual(['success: “Ship” is undone. That lands now.']);
    expect(actions.offered(landed)).not.toContain('take-back');
    // It is back, once the other work was taken back in turn.
    tasks.put(aTask({ id: 'b', takes_back: 'a', status: 'done' }));
    expect(actions.offered(landed)).not.toContain('take-back');
    tasks.put(aTask({ id: 'c', takes_back: 'b', status: 'done' }));
    expect(actions.offered(landed)).toContain('take-back');

    status = 'in_progress';
    await run(landed, 'take-back', true);
    expect(toasts().at(-1)).toBe('success: Later work has changed the same files, so an agent takes “Ship” back.');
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
    expect((await run(both, 'take-back', false)).question).toContain('has changed in tally and web, and lands');
  });

  it('sends what to test only when it was written', async () => {
    const server = serve({ 'POST /tasks/a/test': {} });
    const task = aTask({ id: 'a', status: 'waiting', criteria: ' it greets ' });
    await run(task, 'test', true);
    await run(aTask({ id: 'a', status: 'waiting' }), 'test', true);
    await run(task, 'test', false);
    expect(server.sent('POST /tasks/a/test')).toEqual([{ criteria: 'it greets' }, {}]);
  });

  it('asks before the changes of an agent are lost', async () => {
    serve({ 'PATCH /tasks/a': aTask({ id: 'a', status: 'cancelled' }), 'DELETE /tasks/a': null });
    const working = aTask({ id: 'a', title: 'Ship', status: 'waiting', ...copy });
    expect((await run(working, 'cancel', false)).question).toContain('The changes that the agent made for “Ship” are thrown away.');
    expect((await run(working, 'delete', false)).question).toContain('moves to the trash');
    expect((await run(aTask({ id: 'a' }), 'delete')).question).toBeUndefined();
    const onHost = aTask({ id: 'a', title: 'Ship', ...onGitHub(7), ...copy });
    expect((await run(onHost, 'cancel', false)).question).toContain('are thrown away. Its pull request #7 stays open on GitHub.');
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
    expect(toasts()).toEqual(['success: “Ship” is archived.', 'success: “Ship” is in the trash.']);
    for (const toast of [...useToastStore().toasts]) toast.action!.run();
    await vi.waitFor(() => expect(server.sent('PATCH /tasks/a')).toEqual([{ archived: true }, { archived: false }, { deleted: false }]));
    await settle();
    expect(tasks.tasks.map((t) => t.id)).toEqual(['a']);
  });
});
