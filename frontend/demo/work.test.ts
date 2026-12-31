// The state of the demo, with the recording that is published.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CommentThread, TaskDiff, Message } from '../src/api/types.gen';
import type { Given } from './transport';
import { serverOf } from './server';
import { answered, script } from './stories';
import { Talk } from './talk';
import { Board } from './work';
import { World } from './world';

const [SIGN_OUT, CSV, TAGS, SIGN_IN_PAGE, IMPORT] = ['3', '4', '5', '6', '8'].map((n) => `${n.repeat(8)}-${n.repeat(4)}-4${n.repeat(3)}-8${n.repeat(3)}-${n.repeat(12)}`);
let world: World;
let board: Board;
let ask: (method: string, path: string, body?: unknown) => Promise<Given>;
const told: string[] = [];

beforeEach(async () => {
  world = await World.open();
  // The files of the recording are read in real time, and the agents work in that of the test.
  await world.detail(CSV, 'diff');
  board = new Board(world, script);
  const server = serverOf({ world, board, talk: new Talk(world, answered) });
  ask = (method, path, body) => { const url = new URL(path, 'http://demo'); return server.answer({ method, path: url.pathname, query: url.searchParams, body }); };
  told.length = 0;
  world.channels.listen('/tasks/stream', (text) => { told.push(/^event: (\S+)/.exec(text)![1]); });
  vi.useFakeTimers();
});
afterEach(() => { vi.useRealTimers(); });

const pass = (seconds: number) => vi.advanceTimersByTimeAsync(seconds * 1000);
const said = async (method: string, path: string, body?: unknown) => JSON.parse(String((await ask(method, path, body)).body));
const waiting = () => world.counts()[0].waiting;

describe('an agent', () => {
  it('takes 10 to 20 seconds, and then its work waits', async () => {
    const before = waiting();
    board.start(IMPORT);
    await pass(9);
    expect(world.task(IMPORT).status).toBe('in_progress');
    await pass(11);
    expect(world.task(IMPORT)).toMatchObject({ status: 'waiting', turns: 1, evidence: { shown: 2 } });
    expect(waiting()).toBe(before + 1);
    expect((await world.outputOf(IMPORT)).read()).toContain('"kind":"tool_start"');
    expect(new Set(told)).toEqual(new Set(['task-updated', 'counts', 'agents']));
  });

  it('answers a comment, and the changes are others after it', async () => {
    const before = (await world.detail<TaskDiff>(CSV, 'diff')).diff;
    const { threads: [...all] } = await said('POST', `/api/o/local/w/w1/tasks/${CSV}/comments`, { text: 'Name the columns.', file: 'docs/usage.md', side: 'new', line: 9, folder: '' });
    const { id } = all.at(-1);
    await ask('POST', `/api/o/local/w/w1/tasks/${CSV}/feedback`, { message: '', comments: [id] });
    await pass(20);
    expect((await world.detail<TaskDiff>(CSV, 'diff')).diff).not.toBe(before);
    const { threads } = await said('GET', `/api/o/local/w/w1/tasks/${CSV}/comments`);
    expect(threads.find((thread: { id: string }) => thread.id === id)).toMatchObject({ state: 'answered', said: [{}, { agent: true }] });
  });

  it('gets a comment on code as a new task, and one on a spec in a chat', async () => {
    const at = '/api/o/local/w/w1/comments';
    const on = (path: string) => said('POST', at, { folder: '', path, from: 3, to: 3, lines: 'x', text: 'Say why.' });
    await on('internal/entries/backup.go');
    const { threads: [code, spec] } = await on('specs/core/backup.md');
    const { threads } = await said('POST', `${at}/send`, { threads: [code.id, spec.id], new: false });
    expect(threads.map((t: CommentThread) => [t.state, t.receiver?.kind, t.receiver?.name])).toEqual([['given', 'task', 'Comments on backup.go'], ['given', 'chat', 'Comments on backup.md']]);
    await pass(25);
    expect((await said('GET', at)).threads.map((t: CommentThread) => [t.state, t.said.length])).toEqual([['answered', 2], ['answered', 2]]);
  });

  it('that is stopped says nothing more, and goes on with the same work', async () => {
    board.start(IMPORT);
    await pass(5);
    board.stop(IMPORT);
    const { length } = (await world.outputOf(IMPORT)).read();
    await pass(30);
    expect((await world.outputOf(IMPORT)).read()).toHaveLength(length);
    expect(world.task(IMPORT)).toMatchObject({ status: 'waiting', failure_category: 'stopped' });
    board.resume(IMPORT);
    await pass(20);
    expect(world.task(IMPORT).result).toContain('agentlog import');
  });

  it('gets a message that waited once, with its next turn', async () => {
    const heard = async () => (await world.eventsOf(IMPORT)).filter((e) => e.event_type === 'message').map(({ data }) => { const { text, turn } = data as Message; return [text, turn]; });
    const say = (message: string) => ask('POST', `/api/o/local/w/w1/tasks/${IMPORT}/feedback`, { message });
    board.start(IMPORT);
    await pass(5);
    await say('Skip empty lines.');
    expect([await heard(), world.task(IMPORT).inbox?.length]).toEqual([[], 1]);
    await pass(40);
    expect([await heard(), world.task(IMPORT).inbox]).toEqual([[['Skip empty lines.', 2]], undefined]);

    await say('And the header.');
    await pass(5);
    await say('Say how many there were.');
    board.stop(IMPORT);
    board.resume(IMPORT);
    expect(() => board.resume(IMPORT)).toThrow();
    await pass(40);
    expect(await heard()).toEqual([['Skip empty lines.', 2], ['And the header.', 3], ['Say how many there were.', 4]]);
  });

  it('does what its task is about after it has failed', async () => {
    await ask('POST', `/api/o/local/w/w1/tasks/${TAGS}/resume`);
    await pass(20);
    expect(world.task(TAGS).result).toContain('--by tag');
  });
});

describe('the switches', () => {
  it('do the backlog one after the other, in its order', async () => {
    await ask('PUT', '/api/o/local/w/w1/automation', { autoimplement: true, autosubmit: true });
    expect(world.task(IMPORT).status).toBe('in_progress');
    expect(world.task(SIGN_IN_PAGE).status).toBe('backlog');
    await board.finish(SIGN_OUT);
    await pass(25);
    expect([world.task(IMPORT).status, world.task(SIGN_OUT).status, world.task(SIGN_IN_PAGE).status]).toEqual(['done', 'done', 'in_progress']);
    await pass(25);
    expect(world.task(SIGN_IN_PAGE).status).toBe('done');
    // A task with open problems is for a person.
    expect(world.task(CSV).status).toBe('waiting');
  });
});

describe('shipping', () => {
  it('merges a pull request and releases it', async () => {
    const page = await said('GET', '/api/o/local/w/w1/shipping');
    const { pull } = page.coming.find((one: { pull: { ready: boolean } }) => one.pull.ready);
    await ask('POST', '/api/o/local/w/w1/shipping/merge', { folder: '/home/mara/agentlog', number: pull.number, head: pull.head, way: 'now' });
    const [repository] = world.shipping.repositories;
    expect(repository.waiting[0]).toMatchObject({ title: pull.title, commit: repository.releasable });
    const released = ask('POST', '/api/o/local/w/w1/shipping/release', { folder: '/home/mara/agentlog', commit: repository.releasable, version: 'v0.5.0', notes: '' });
    await pass(2);
    expect((await released).status).toBe(200);
    expect([repository.releases[0].tag, repository.waiting.length, repository.next[0]]).toEqual(['v0.5.0', 0, 'v0.5.1']);
  });
});

describe('the folder of the project', () => {
  it('gets the commits of others and sends its own', async () => {
    expect(await said('GET', '/api/o/local/w/w1/git/status')).toMatchObject([{ ahead_count: 1, behind_count: 2 }]);
    const synced = said('POST', '/api/o/local/w/w1/git/sync', {});
    await pass(1);
    expect(world.branch.syncing).toBe(true);
    await pass(1);
    expect(await synced).toEqual({ got: 2 });
    expect(world.branch).toMatchObject({ syncing: false, ahead_count: 0, behind_count: 0 });
  });
  it('starts the app and ends it', async () => {
    await ask('POST', '/api/o/local/w/w1/previews/folder');
    const phase = () => world.previews.find((p) => p.of === 'folder')?.programs[0].phase;
    expect(phase()).toBe('starting');
    await pass(2);
    expect(phase()).toBe('running');
    await ask('DELETE', '/api/o/local/w/w1/previews/folder');
    expect(phase()).toBeUndefined();
  });
});

describe('what the demo does not do', () => {
  it('is refused in one sentence', async () => {
    const { status, body } = await ask('DELETE', `/api/o/local/w/w1/tasks/${CSV}`);
    expect([status, JSON.parse(String(body))]).toEqual([403, { error: { code: 'demo', message: 'The demo cannot do this. Install Wallfacer to try it.' } }]);
  });

  it('is noted when somebody only wants to read it', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    expect((await ask('GET', '/api/o/local/w/w1/never/recorded')).status).toBe(404);
    expect(window.__WALLFACER_DEMO__!.asked).toContain('GET /never/recorded');
  });
});

describe('an issue or an error in the Inbox', () => {
  const ERROR = 'error 4107';
  const inInbox = async () => (await said('GET', '/api/inbox')).items.flatMap((item: { event?: { id: string } }) => item.event?.id ?? []);
  const onShipping = async () => (await said('GET', '/production')).errors.find((e: { fault: { id: string } }) => e.fault.id === '4107');

  it('becomes a task with what its agent has written, once', async () => {
    expect(await inInbox()).toEqual(['issue 45', ERROR]);
    const { id } = await said('POST', '/inbox-events/task', { id: ERROR });
    expect(world.task(id)).toMatchObject({ status: 'backlog', title: 'Wait for the answer before the page shows the week', criteria: '- The page opens on a slow connection\n- The page says that the week is loading' });
    expect(await inInbox()).toEqual(['issue 45']);
    expect(await onShipping()).toMatchObject({ waits: false, repair: { task: { id }, stage: 'in_work' } });
    expect((await ask('POST', '/inbox-events/task', { id: ERROR })).status).toBe(404);
  });

  it('is gone from both pages when it is ignored', async () => {
    await ask('POST', '/inbox-events/ignore', { id: ERROR });
    expect([await inInbox(), (await onShipping()).aside]).toEqual([['issue 45'], true]);
  });

  it('comes from the sources that the settings show', async () => {
    const taken = ({ sources }: { sources: { id: string; takes: string; label: string }[] }) => sources.map((s) => `${s.id} ${s.takes} ${s.label}`.trim());
    expect(taken(await said('PUT', '/inbox-sources/errors', { takes: 'create' }))).toEqual(['github ask ready for agent', 'linear off', 'errors create']);
    expect(taken(await said('PUT', '/inbox-sources/github', { label: '' }))).toEqual(['github off', 'linear off', 'errors create']);
  });
});
