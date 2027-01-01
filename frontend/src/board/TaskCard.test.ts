import { beforeEach, describe, expect, it } from 'vitest';
import { aWorkspace, control, key, openWorkspace, press, serve, settle, show, stores, textsIn, windowIs } from '../../tests/page';
import { settingsWith } from '../../tests/models';
import { aPull } from '../../tests/shipping';
import { aTask, onGitHub, toTask } from '../../tests/task';
import type { Project, Task } from '../api/types';
import type { AgentAction, HookRun, LandingProblem } from '../api/types.gen';
import { usePreviews } from '../preview/previews';
import { useProjectsStore } from '../projects/projects';
import { useAgentsStore } from '../stores/agents';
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
const large = () => useBoardStore().change({ cards: 'large' });
const text = (host: ParentNode, selector: string) => [...host.querySelectorAll(selector)].map((el) => el.textContent!.replace(/\s+/g, ' ').trim());

describe('a card', () => {
  it('opens the task by a link, whose name is the task’s', async () => {
    const { host } = await card({ id: 'a1' });
    expect(control('Say hello', host).getAttribute('href')).toBe('/board?task=a1');
  });

  it('has its age in the tooltip', async () => {
    const { host } = await card({ created_at: '2026-12-01T10:00:00Z' });
    expect(control('Say hello', host).title).toMatch(/^Say hello\nCreated .*Dec 1/);
    expect(host.textContent).not.toMatch(/ago/);
  });

  it('has the text of the task only when that is asked for, or when the filter has found something in it', async () => {
    const { host } = await card({ prompt: 'Greet everyone' });
    expect(text(host, '.task-card__excerpt')).toEqual([]);
    useBoardStore().filter = 'hello';
    await settle();
    expect(text(host, '.task-card__excerpt')).toEqual([]);
    useBoardStore().filter = 'everyone';
    await settle();
    expect(text(host, '.task-card__excerpt')).toEqual(['Greet everyone']);
  });

  it('shows the start of the prompt under a title, and never the first line twice', async () => {
    large();
    expect(text((await card({ prompt: 'Greet **everyone**' })).host, '.task-card__excerpt')).toEqual(['Greet everyone']);
    const { host } = await card({ title: '', prompt: '# `Greet`\nand wave' });
    expect(text(host, '.task-card__link')).toEqual(['Greet']);
    expect(text(host, '.task-card__excerpt')).toEqual(['and wave']);
  });

  it('says what it was made from, and leads there', async () => {
    openWorkspace('one', ['/srv/app'], { github: ['https://github.com/acme/app'] });
    const issue = { kind: 'issue' as const, source: 'acme/app', id: '12', title: 'The wrong week', url: 'https://github.com/acme/app/issues/12' };
    const link = control('#12', (await card({ about: issue })).host);
    expect([link.getAttribute('href'), link.title]).toEqual([issue.url, 'The wrong week']);
    const error = { kind: 'error' as const, source: 's1', id: '7', title: 'week is undefined', url: 'https://sentry.example/7' };
    expect(control('Production error', (await card({ about: error })).host).getAttribute('href')).toBe(error.url);
    // A command does not have to say where more can be read.
    const { host } = await card({ about: { ...error, url: '' } });
    expect(text(host, 'span.task-card__origin')).toEqual(['Production error']);
  });

  it('says that a title is being found, with the prompt below', async () => {
    const { host } = await card({ title: '', title_generating: true, prompt: 'Greet\neveryone' });
    expect(text(host, '.task-card__link')[0]).toMatch(/Generating title/);
  });

  it('leads to its app while that runs', async () => {
    const program = { name: 'web', phase: 'running' as const, framed: true };
    usePreviews().all = [{ of: 'a1', started_at: '2026-12-25T10:00:00Z', programs: [program] }];
    const { host } = await card({ id: 'a1', status: 'waiting' });
    expect(control('Preview: running', host).getAttribute('href')).toBe('/board?task=a1&tab=preview');
    usePreviews().all = [{ of: 'a1', started_at: '2026-12-25T10:00:00Z', programs: [program, { ...program, name: 'api', phase: 'ended', end: 'itself', code: 1 }] }];
    await settle();
    expect(control('Preview: exited with code 1', host)).toBeTruthy();
    usePreviews().all = [];
    await settle();
    expect(text(host, '.task-notes li')).toEqual([]);
  });

  it('shows what the agent answered once it has', async () => {
    large();
    const { host } = await card({ status: 'waiting', prompt: 'Greet', result: '## Done\n\nIt says hello.' });
    expect(text(host, '.task-card__excerpt')).toEqual(['Done It says hello.']);
  });

  const checked: Partial<Task> = {
    hooks: [{ id: 'r1', name: 'Review', kind: 'review', moment: 'landing', of: 'review', folder: '', trees: {}, started: '', outcome: 'failed', problems: 1 }],
    inbox: [toTask('m1', 'Look', { from: { kind: 'task', task: 't2' } })],
  };
  it('says one thing, which is why it is in its state or else what needs the eye', async () => {
    const place = { worktree_paths: { '/r': '/w' } };
    expect(text((await card({ status: 'failed', failure_category: 'agent_error', ...checked, ...place }, { behind: 3 })).host, '.task-notes > li')).toEqual(['Agent error']);
    expect(text((await card({ status: 'waiting', ...checked, ...place }, { behind: 3 })).host, '.task-notes > li')).toEqual(['Review found 1 problem']);
  });

  it('says all of it when that is asked for: why it is in its state, what needs the eye, and the rest', async () => {
    large();
    const lines = (host: ParentNode) => [...host.querySelectorAll('.task-notes > li')].map((li) => (li.querySelector('svg') ? '*' : '') + li.textContent!.trim());
    const inColumn = { inColumn: true };
    expect(lines((await card({ status: 'failed', failure_category: 'agent_error', ...checked })).host)).toEqual(['Agent error', '1 unread message']);
    expect(lines((await card({ status: 'waiting', ...checked }, inColumn)).host)).toEqual(['*Review found 1 problem', '1 unread message']);
  });

  it('says on a large card how far the base branch has gone on, and catches up with it', async () => {
    const server = serve({ 'POST /tasks/t1/sync': {} });
    large();
    await card({ status: 'waiting', worktree_paths: { '/r': '/w' } }, { behind: 3 });
    expect(text(document, '.task-notes > li').at(-1)).toMatch(/^3 commits behind/);
    await press('Sync');
    expect(server.calls.map((c) => c.call)).toContain('POST /tasks/t1/sync');
  });

  it('has nothing to press in the notes of a line, where they can be cut off, and offers it in the menu', async () => {
    serve({});
    usePreviews().all = [{ of: 't1', started_at: '2026-12-25T10:00:00Z', programs: [{ name: 'web', phase: 'running', framed: true }] }];
    const { host } = await card({ status: 'waiting', worktree_paths: { '/r': '/w' } }, { row: true });
    expect(text(host, '.task-notes > li')).toEqual(['Preview: running']);
    expect(host.querySelectorAll('.task-notes :is(a, button)')).toHaveLength(0);
    await press(/^More for/);
    expect(control('Sync')).toBeTruthy();
  });

  it('waits for GitHub without a step for the person', async () => {
    serve({});
    // A pull request is only brought up to date when its repository wants it so.
    await card({ ...onGitHub(7), worktree_paths: { '/r': '/w' } }, { behind: 3 });
    expect(text(document, '.task-notes > li')).toEqual(['Waiting for pull request', '#7']);
    expect(() => control('Merge')).toThrow();
  });

  it('says how far accepted work is, and lets it be taken out', async () => {
    const server = serve({ 'POST /tasks/t1/take-out': {} });
    await card({ status: 'committing', targets: { '/r': 'main' }, landing: { accepted_at: '', in: { '/r': { place: 2 } } } });
    expect(text(document, '.task-notes > li')).toEqual(['2nd for main']);
    await press(/^More/);
    await press('Leave queue');
    expect(server.calls.map((c) => c.call)).toContain('POST /tasks/t1/take-out');
  });

  it('lets a task that ran out of time go on by R, and does not begin it again', async () => {
    const server = serve({ 'POST /tasks/t1/resume': { status: 'resumed' } });
    await card({ status: 'failed', failure_category: 'timeout', session_id: 's' });
    await key(document.querySelector('[data-card-link]')!, 'r');
    expect(server.sent('POST /tasks/t1/resume')).toHaveLength(1);
    expect(server.calls.filter((c) => c.call.startsWith('PATCH'))).toEqual([]);
  });

  it('has what is used of a budget as a bar while its agent works', async () => {
    const budgeted = { budget: { minutes: 45, cost_usd: 5 }, usage: { input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 5.4 } };
    const bar = (host: ParentNode) => [...host.querySelectorAll('[role="progressbar"]')].map((p) => [p.getAttribute('aria-valuenow'), p.getAttribute('title')]);
    const { host: works } = await card({ status: 'in_progress', worked_ms: 31.9 * 60_000, ...budgeted });
    expect(bar(works)).toEqual([['100', 'Budget: 31 of 45 min, $5.40 of $5.00']]);
    const { host: half } = await card({ status: 'in_progress', worked_ms: 18 * 60_000, budget: { minutes: 45 } });
    expect(bar(half)).toEqual([['40', 'Budget: 18 of 45 min']]);
    expect(bar((await card({ status: 'in_progress', worked_ms: 18 * 60_000 })).host)).toEqual([]);
    const { host: over } = await card({ status: 'done', worked_ms: 31.9 * 60_000, ...budgeted });
    expect(bar(over)).toEqual([]);
    expect(over.textContent).not.toContain('$5.40');
    large();
    await settle();
    expect(over.textContent).toContain('$5.40');
  });

  it('says what its agent does now, and for how long', async () => {
    const step = (name: string, outcome?: 'done') => ({ name, agent: name, started_at: '', outcome });
    const { host } = await card({ status: 'in_progress', started_at: new Date(Date.now() - 125_000).toISOString(), steps: [step('Plan', 'done'), step('Write the code')] as unknown as Task['steps'] });
    expect(text(host, '.task-card__live')[0]).toBe('Write the code · 2m');
  });

  it('says what its agent does at this moment, in the same line, and all of it in the tooltip', async () => {
    const { host } = await card({ id: 'a', status: 'in_progress', started_at: new Date(Date.now() - 125_000).toISOString() });
    const line = host.querySelector('.task-card__live')!;
    const at = async (action?: AgentAction) => {
      useAgentsStore().all = [{ kind: 'task', id: 'a', activity: 'implementation', started_at: '', action }, { kind: 'task', id: 'a', activity: 'title', started_at: '' }];
      await settle();
      expect(host.querySelector('.task-card__live'), 'the line stays').toBe(line);
      return text(host, '.task-card__live')[0];
    };
    expect(await at()).toBe('Running · 2m');
    expect(await at({ tool: 'Read', on: 'internal/report/week.go', since: '2026-12-31T10:00:00Z' })).toBe('Reading week.go · 2m');
    expect(control('Say hello', host).title).toMatch(/^Say hello\nReading internal\/report\/week\.go\nSince .*\n/);
    expect(await at({ since: '2026-12-31T10:00:09Z' })).toBe('Thinking · 2m');
    expect(await at()).toBe('Running · 2m');
  });

  it('leaves that line to it alone, with a note among what else is known', async () => {
    const { host } = await card({ status: 'in_progress', tags: ['cli'], inbox: [{ id: 'm', from: { kind: 'person' }, text: 'And the docs', sent: '2026-12-31T10:00:00Z' }] }, { inColumn: true });
    expect(text(host, '.task-card__state')).toEqual([expect.stringMatching(/^Running · \S+$/)]);
    expect(text(host, '.task-card__facts')[0]).toMatch(/^Message queued ?cli$/);
    large();
    await settle();
    expect(text(host, '.task-card__state'), 'also when all notes are there').toEqual([expect.stringMatching(/^Running · \S+$/)]);
  });

  it('names the check that runs, and says that its work is reviewed', async () => {
    const run = (name: string, outcome?: HookRun['outcome'], kind: HookRun['kind'] = 'command') => ({ id: name, name, outcome, kind }) as HookRun;
    const works = async (...hooks: HookRun[]) => text((await card({ status: 'in_progress', started_at: new Date(Date.now() - 125_000).toISOString(), hooks })).host, '.task-card__live')[0];
    expect(await works(run('make lint', 'passed'), run('make test'))).toBe('make test · 2m');
    expect(await works(run('make test', 'passed'), run('Review', undefined, 'review'))).toBe('Reviewing · 2m');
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
    expect(text(document, '.task-notes > li')).toEqual(['Unblocked']);
  });
});

describe('a card says what matters in its state', () => {
  /** Everything on it below its title, but the menu. */
  const below = (host: ParentNode) => {
    const el = host.querySelector('article')!.cloneNode(true) as HTMLElement;
    for (const out of el.querySelectorAll('h3, .task-card__corner')) out.remove();
    return textsIn(el);
  };
  const inColumn = { inColumn: true };
  const hoursAgo = (n: number) => new Date(Date.now() - n * 3600_000 - 5000).toISOString();

  it('backlog: what it is blocked by, or when it starts', async () => {
    useTaskStore().replace([aTask({ id: 'a', title: 'Parser', status: 'in_progress' })]);
    expect(below((await card({ depends_on: ['a'] }, inColumn)).host)).toBe('Blocked by Parser');
    expect(below((await card({ scheduled_at: new Date(Date.now() + 2.5 * 3600_000).toISOString() }, inColumn)).host)).toBe('Starts in 2h 30m');
    expect(below((await card({}, inColumn)).host)).toBe('');
  });

  it('in progress: one line, whatever is known of it', async () => {
    const { host } = await card({ status: 'in_progress', started_at: hoursAgo(1) }, inColumn);
    expect(below(host)).toBe('Running · 1h');
  });

  it('in progress: a step by its name, unless it is the work itself, and a conflict once', async () => {
    const does = async (agent: string, name: string, more = {}) => below((await card({ status: 'in_progress', started_at: hoursAgo(1), steps: [{ agent, name, turn: 1 }], ...more }, inColumn)).host);
    expect(await does('impl', 'Implementation')).toBe('Running · 1h');
    expect(await does('scout', 'Look for leaks')).toBe('Look for leaks · 1h');
    const inbox = [{ id: 'm1', from: { kind: 'wallfacer' as const }, text: 'It does not fit.', about: 'conflict', turn: 2, at: hoursAgo(1) }];
    expect(await does('impl', 'Implementation', { inbox })).toBe('Resolving conflict · 1h');
  });

  it('waiting: the question of its agent, and since when, without a button that ends it', async () => {
    const { host } = await card({ status: 'waiting', session_id: 's', updated_at: hoursAgo(3), result: 'There are two ways. Shall I keep the old file?\n\n- Yes\n- No' }, inColumn);
    expect(below(host)).toBe('Shall I keep the old file? 3h');
    await press('More for “Say hello”', host);
    expect(control('Merge')).toBeTruthy();
  });

  it('waiting: what its agent says that it asks, also when its answer does not end with that', async () => {
    const { host } = await card({ status: 'waiting', session_id: 's', updated_at: hoursAgo(3), question: 'How long may it take?', result: 'One question first.\n\nI would take 10 seconds.', evidence: {} }, inColumn);
    expect(below(host)).toBe('How long may it take? 3h');
  });

  it('waiting: what its agent has done, how much is proven, and the merge', async () => {
    const { host } = await card({ status: 'waiting', updated_at: hoursAgo(30), result: '**The total is right now.** All 12 tests pass.', evidence: { shown: 3 } }, inColumn);
    expect(below(host)).toBe('The total is right now. 3 of 3 1d Merge');
  });

  it('waiting: what is not proven, which comes before the merge', async () => {
    const { host } = await card({ status: 'waiting', updated_at: hoursAgo(1), result: 'The total is right now.', evidence: { shown: 2, not_checked: 1 } }, inColumn);
    expect(below(host)).toBe('The total is right now. 2 of 3 1h');
  });

  it('waiting: what has failed in place of how the agent ended, and no merge', async () => {
    const failed = { id: 'h', name: 'make test', moment: 'done', outcome: 'failed', started: hoursAgo(1), ended: hoursAgo(1) } as HookRun;
    const { host } = await card({ status: 'waiting', updated_at: hoursAgo(1), result: 'The total is right now.', hooks: [failed] }, inColumn);
    expect(below(host)).toBe('“make test” failed 1h');
    const stopped = (problem: LandingProblem) => ({ accepted_at: '', stop: { problem, text: 'See the output.' } });
    expect(below((await card({ status: 'waiting', updated_at: hoursAgo(1), landing: stopped('check') }, inColumn)).host)).toBe('Check failed 1h');
    // To merge again follows on something that the person does first, which the task names.
    expect(below((await card({ status: 'waiting', updated_at: hoursAgo(1), landing: stopped('in_the_way') }, inColumn)).host)).toBe('Uncommitted changes 1h');
  });

  it('waiting for GitHub: that alone, as the person is not waited for', async () => {
    const { host } = await card({ ...onGitHub(7), updated_at: hoursAgo(3), result: 'The total is right now.' }, inColumn);
    expect(below(host)).toBe('Waiting for pull request #7');
  });

  it('failed: what went wrong, in the words that are known of it', async () => {
    const { host } = await card({ status: 'failed', failure_category: 'agent_error', updated_at: hoursAgo(2), result: 'API Error: 529 overloaded' }, inColumn);
    expect(below(host)).toBe('Failed Agent error API Error: 529 overloaded 2h Retry');
    // The answer of an agent that ran out of time is not what went wrong.
    expect(below((await card({ status: 'failed', failure_category: 'timeout', session_id: 's', updated_at: hoursAgo(2), result: 'I begin with the parser.' }, inColumn)).host)).toMatch(/^[^.]+ 2h Resume$/);
  });

  it('done: the size of its change, and where that is', async () => {
    const size = { added: 84, removed: 2, files: 3 };
    const done = { status: 'done', commit_hashes: { '/r': 'c1' }, targets: { '/r': 'trunk' } } as const;
    expect(below((await card(done, { ...inColumn, size })).host)).toBe('trunk +84 −2');
    expect(below((await card({ status: 'done', unchanged: true }, inColumn)).host)).toBe('No changes');
    expect(below((await card({ ...onGitHub(7), status: 'done' }, { ...inColumn, size })).host)).toBe('Not merged #7 +84 −2');
    useTaskStore().replace([aTask({ id: 'back', takes_back: 't1', status: 'done' })]);
    expect(below((await card(done, { ...inColumn, size })).host)).toBe('Reverted +84 −2');
  });
});

describe('the pull requests of a task are on its card', () => {
  const ref = (number: number, over = {}) => ({ id: `P${number}`, number, url: `https://github.example/a/pull/${number}`, ...over });
  const landed = (number: number) => ({ status: 'done', commit_hashes: { '/r': 'c1' }, targets: { '/r': 'main' }, merges: [{ at: '2026-12-25T10:00:00Z', commits: { '/r': 'c1' }, pulls: { '/r': ref(number, { merged: 'c1' }) } }] }) as Partial<Task>;
  const links = (host: ParentNode) => [...host.querySelectorAll<HTMLAnchorElement>('a[target="_blank"]')].map((a) => [a.getAttribute('aria-label'), a.getAttribute('href'), a.rel]);
  const toPull = (number: number) => [`Pull request #${number} on GitHub`, `https://github.example/a/pull/${number}`, 'noopener'];

  it('in place of the branch once it is merged through one, and the task stays closed when that is opened', async () => {
    const { host, router } = await card(landed(38), { inColumn: true });
    expect(text(host, '.task-card__facts')).toEqual(['#38']);
    expect(links(host)).toEqual([toPull(38)]);
    const link = control('Pull request #38 on GitHub', host);
    link.addEventListener('click', (e) => e.preventDefault());
    link.click();
    await settle();
    expect(router.currentRoute.value.query.task).toBeUndefined();
  });

  it('beside why it waits while one is open, and among the facts of a line, where notes can be cut off', async () => {
    const open = { status: 'waiting', pulls: { '/r': ref(42) } } as const;
    const pull = { pull: aPull({ number: 42 }), fact: { dot: 'warn', text: 'bo requested changes' } };
    const { host } = await card(open, { inColumn: true, pull });
    expect(text(host, '.task-notes > li')).toEqual(['bo requested changes', '#42']);
    expect(links(host)).toEqual([toPull(42)]);
    const line = (await card(open, { row: true, pull })).host;
    expect([text(line, '.task-notes > li'), text(line, '.task-card__facts')]).toEqual([['bo requested changes'], ['#42']]);
    // Without a note there is no line for it above the facts.
    expect(text((await card(open, { inColumn: true })).host, '.task-card__facts')).toEqual(['#42']);
  });

  it('with the one that a note is about named there when there are several', async () => {
    const pull = { pull: aPull({ number: 9 }), fact: { dot: 'err', text: 'Conflicts with main' } };
    const { host } = await card({ status: 'waiting', pulls: { '/a': ref(7), '/b': ref(9) } }, { inColumn: true, pull });
    expect(text(host, '.task-notes > li')).toEqual(['#9 · Conflicts with main', '#7', '#9']);
  });

  it('beside the branch of a folder that was merged without one, and not once the work is reverted', async () => {
    const both = { ...landed(38), commit_hashes: { '/r': 'c1', '/s': 'c2' }, targets: { '/r': 'main', '/s': 'trunk' } };
    expect(text((await card(both, { inColumn: true })).host, '.task-card__facts')).toEqual(['trunk#38']);
    useTaskStore().replace([aTask({ id: 'back', takes_back: 't1', status: 'done' })]);
    expect(links((await card(landed(38), { inColumn: true })).host)).toEqual([]);
  });
});

describe('a fact is on a card only where it tells the cards apart', () => {
  const model = (host: ParentNode) => [...host.querySelectorAll('.task-card__corner [role="img"]')].map((el) => el.getAttribute('aria-label'));

  it('the model, when the tasks have more than one', async () => {
    useTaskStore().replace([aTask(), aTask({ id: 't2' })]);
    const { host } = await card({});
    expect(model(host)).toEqual([]);
    useTaskStore().put(aTask({ id: 't2', model_override: 'opus' }));
    await settle();
    expect(model(host)).toEqual(['GPT-5']);
    useBoardStore().change({ group: 'model' });
    await settle();
    expect(model(host), 'the head of the column has it').toEqual([]);
  });

  it('not the model that a running agent has not named yet, when it is of the same account', async () => {
    const ran = (sandbox: 'claude' | 'codex', model_name: string) => ({ environment: { sandbox, model_name, api_base_url: '', recorded_at: '' } });
    const first = ran('claude', 'claude-opus-5-6');
    useTaskStore().replace([aTask(first), aTask({ id: 't2', status: 'in_progress', ...ran('claude', '') })]);
    const { host } = await card(first);
    expect(model(host)).toEqual([]);
    useTaskStore().put(aTask({ id: 't2', status: 'in_progress', ...ran('codex', '') }));
    await settle();
    expect(model(host)).toHaveLength(1);
  });

  it('the project, when there are several on the board', async () => {
    useProjectsStore().tell([{ id: '', name: 'General' }, { id: 'web', name: 'Website' }] as Project[]);
    useTaskStore().replace([aTask({ project: 'web' }), aTask({ id: 't2', project: 'web' })]);
    const { host } = await card({ project: 'web' });
    expect(host.textContent).not.toContain('Website');
    useTaskStore().put(aTask({ id: 't2' }));
    await settle();
    expect(host.textContent).toContain('Website');
  });

  it('a tag, unless all have it', async () => {
    useTaskStore().replace([aTask({ tags: ['ui', 'web'] }), aTask({ id: 't2', tags: ['web'] })]);
    const { host } = await card({ tags: ['ui', 'web'] });
    expect(text(host, '.task-card__tag')).toEqual(['ui']);
  });
});

it('has only its step to press on a phone, at the left, as the open task has everything', async () => {
  windowIs(390);
  const { host } = await card({ status: 'waiting' });
  expect([...host.querySelectorAll('button')].map((b) => b.textContent)).toEqual(['Merge']);
});

describe('the buttons of a card', () => {
  const menu = () => [...document.querySelectorAll('[role^="menuitem"]')].map((el) => el.textContent!.trim());

  const REFUSED: Pick<Task, 'hooks'> = { hooks: [{ id: 'r1', name: 'Review', kind: 'review', moment: 'landing', of: 'review', folder: '', trees: {}, started: '2026-12-25T10:00:00Z', ended: '2026-12-25T10:01:00Z', outcome: 'failed', problems: 1 }] };

  it('are the next step of a task, and a menu with the others', async () => {
    for (const [task, next, others] of [
      [{}, 'Start', ['Plan']],
      [{ status: 'waiting', session_id: 's' }, 'Merge', ['Resume', 'Cancel']],
      [{ status: 'waiting', session_id: 's', ...REFUSED }, '', ['Resume', 'Merge']],
      [{ status: 'waiting', session_id: 's', unchanged: true, result: 'Hello!\n\nWhat would you like to work on?' }, 'Done', ['Resume', 'Cancel']],
      [{ status: 'failed', session_id: 's' }, 'Resume', ['Retry']],
      [{ status: 'done' }, '', ['Archive', 'Retry', 'Delete']],
    ] as const) {
      const { host } = await card(task);
      expect([...host.querySelectorAll('.task-card__step')].map((b) => b.getAttribute('aria-label'))).toEqual(next ? [next] : []);
      await press('More for “Say hello”', host);
      expect(menu()).toEqual(expect.arrayContaining([...others]));
      expect(menu()).not.toContain(next);
      await press('More for “Say hello”', host);
    }
  });

  it('say what becomes of the work, which is a choice of the workspace', async () => {
    const { workspace } = aWorkspace('one', ['/srv/app']);
    openWorkspace('one', ['/srv/app'], { workspace: { ...workspace, shipping: { ...workspace.shipping, land: 'pull' } } });
    const { host } = await card({ status: 'waiting' });
    expect(host.querySelector('.task-card__step')!.textContent).toBe('Create pull request');
  });

  it('do not open the task', async () => {
    serve({ 'PATCH /tasks/t1': aTask({ status: 'in_progress' }) });
    useTaskStore().replace([aTask()]);
    const { router } = await card({});
    await press('Start');
    expect(router.currentRoute.value.query.task).toBeUndefined();
    expect(useTaskStore().find('t1')?.status).toBe('in_progress');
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
