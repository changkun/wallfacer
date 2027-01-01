import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';
import { control, FakeStream, field, fill, press, Refusal, serve, settle, show, stores, textsIn, wordsOf, type Answers } from '../../../tests/page';
import { aKept, listed } from '../../../tests/files';
import { settingsWith } from '../../../tests/models';
import { aTask, historyOf } from '../../../tests/task';
import type { TaskEvent, TaskRecord } from '../../api/types';
import type { EventType, OversightPhase, TaskOversight } from '../../api/types.gen';
import { useConfigStore } from '../../stores/config';
import { useTaskStore } from '../../stores/tasks';
import TaskPage from './TaskPage.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});
afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); });

const says = () => document.body.textContent!.replace(/\s+/g, ' ');
const panel = () => document.querySelector('#open-task-panel')!;

let id = 0;
/** The day of the tests, so that no time has a date before it. */
const today = (time: string) => { const d = new Date(); const [hours, minutes, seconds] = time.split(':').map(Number); d.setHours(hours, minutes, seconds, 0); return d.toISOString(); };
const event = (event_type: EventType, data: unknown, created_at = today('10:00:00')): TaskEvent => ({ id: ++id, task_id: 't1', event_type, data, created_at });
const started = () => event('state_change', { from: 'backlog', to: 'in_progress' });
const going = { status: 'in_progress' } as const;
const tool = (name: string, time?: string) => ({ kind: 'tool_start', tool: { name }, ...(time && { at: Date.parse(today(time)) }) });
const phase = (time: string, title: string, turn = 1): OversightPhase => ({ timestamp: today(time), turn, title, summary: `About ${title}` });
const summary = (time: string, ...phases: OversightPhase[]): TaskOversight => ({ status: 'ready', generated_at: today(time), phases });
const span = (n: number, from: string, to?: string, of = 'implementation') => [
  event('span_start', { phase: 'agent_turn', label: `${of}_${n}` }, today(from)), ...(to ? [event('span_end', { phase: 'agent_turn', label: `${of}_${n}` }, today(to))] : []),
];

async function open<Call extends string>(over: Partial<TaskRecord> = {}, answers?: Answers<Call>, tab = 'activity') {
  const store = useTaskStore();
  store.put(aTask({ status: 'waiting', turns: 1, session_id: 's', ...over }));
  const server = serve({
    'GET /tasks/{id}/spans': { spans: [] }, 'GET /tasks/{id}/turn-usage': [], 'GET /tasks/{id}/comments': { threads: [] }, 'GET /tasks/{id}/oversight': { status: 'pending' },
    'GET /tasks/{id}/pr': { repositories: [], offered: false }, 'GET /tasks/{id}/shipping': { ways: [] }, 'GET /tasks/{id}/events': historyOf([]),
  }, answers);
  const { router } = await show(defineComponent(() => () => h(TaskPage, { task: store.find('t1') as TaskRecord, tab })), { pinia });
  return { server, router, store };
}
const lines = (...events: object[]) => events.map((e) => `${JSON.stringify(e)}\n`).join('');
/** What the agents have printed, once they have stopped. */
async function printed(...events: object[]) {
  const stream = FakeStream.of('/tasks/t1/logs');
  stream.print(lines(...events));
  stream.end();
  await settle();
}
/** What an agent prints while it works. */
async function prints(...events: object[]) {
  FakeStream.of('/tasks/t1/logs').print(lines(...events));
  await new Promise((r) => { setTimeout(r, 160); });
  await settle();
}
/** Presses an entry of the menu of the activity. */
const inMore = async (label: string) => { await press('More'); await press(label); };
const headings = () => [...document.querySelectorAll('.part')].map((p) => `${(p as HTMLDetailsElement).open ? '▾' : '▸'} ${wordsOf(p.querySelector('.part__title')!)}`);
const items = () => [...document.querySelectorAll('.story > li')].map((li) => textsIn(li.querySelector('summary') ?? li).replace(/ [AP]M$/, ''));

describe('the story of a task', () => {
  const happened = () => [
    started(), ...span(1, '10:00:10', '10:05:00'), event('state_change', { from: 'in_progress', to: 'waiting', trigger: 'system' }, today('10:05:01')),
    event('message', { id: 'm1', from: { kind: 'person' }, text: 'Shorter, **please**' }, today('10:20:00')), event('state_change', { from: 'waiting', to: 'in_progress', trigger: 'feedback' }, today('10:20:00')),
    ...span(2, '10:20:05', '10:22:00'), event('state_change', { from: 'in_progress', to: 'waiting', trigger: 'system' }, today('10:22:01')),
  ];
  const work = [
    { kind: 'turn', turn: 1 }, tool('Read', '10:01:00'), tool('Edit', '10:03:00'), { kind: 'assistant', text: 'It greets.', at: Date.parse(today('10:04:59')) },
    { kind: 'turn', turn: 2 }, tool('Write', '10:21:00'), { kind: 'assistant', text: 'It is shorter.' },
  ];

  it('is what was written, done and answered, in its order', async () => {
    await open({ turns: 2 }, { 'GET /tasks/t1/events': historyOf(happened()) });
    await printed(...work);
    expect(items()).toEqual([
      'Started 10:00', expect.stringMatching(/^Turn 1 \d+m$/), 'It greets.', 'Shorter, please', expect.stringMatching(/^Turn 2 \d+m$/), 'It is shorter.', 'Waiting 10:22',
    ]);
    expect([...document.querySelectorAll('.part__head')].map((h) => h.getAttribute('title'))).toEqual([expect.stringMatching(/^10:01/), expect.stringMatching(/^10:21/)]);
    expect(document.querySelector('.message strong')?.textContent).toBe('please');
    expect(headings()).toEqual(['▾ Turn 1', '▾ Turn 2']);
  });

  it('has the phases of the summary as folded headings, each with its steps', async () => {
    const phases = summary('10:23:00', phase('10:01:00', 'Read the code'), phase('10:03:00', 'Add the greeting'), phase('10:21:00', 'Shorten it', 2));
    await open({ turns: 2 }, { 'GET /tasks/t1/events': historyOf(happened()), 'GET /tasks/t1/oversight': phases });
    await printed(...work);
    expect(headings()).toEqual(['▸ Read the code', '▸ Add the greeting', '▸ Shorten it']);
    expect(document.querySelectorAll('.step')).toHaveLength(0);
    await press(/^Add the greeting/);
    expect(headings()).toEqual(['▸ Read the code', '▾ Add the greeting', '▸ Shorten it']);
    expect(textsIn(document.querySelector('.part__body')!)).toMatch(/^About Add the greeting Edit/);
    await inMore('Expand');
    expect(headings()).toEqual(['▾ Read the code', '▾ Add the greeting', '▾ Shorten it']);
    await inMore('Collapse');
    expect(headings()).toEqual(['▸ Read the code', '▸ Add the greeting', '▸ Shorten it']);
  });

  it('keeps open what was done while the person looked on, when the summary comes', async () => {
    let written: TaskOversight = { status: 'pending', generated_at: '' };
    const { store } = await open(going, { 'GET /tasks/t1/events': historyOf([started(), ...span(1, '10:00:10')]), 'GET /tasks/t1/oversight': () => written });
    await prints({ kind: 'turn' }, tool('Read', '10:01:00'), tool('Edit', '10:03:00'));
    expect(headings()).toEqual(['▾ Turn 1']);
    written = summary('10:23:00', phase('10:01:00', 'Read the code'), phase('10:03:00', 'Add the greeting'));
    store.put(aTask({ status: 'waiting', turns: 1, session_id: 's', updated_at: today('10:06:00') }));
    await settle();
    await printed({ kind: 'turn', turn: 1 }, tool('Read', '10:01:00'), tool('Edit', '10:03:00'));
    await expect.poll(headings).toEqual(['▾ Read the code', '▾ Add the greeting']);
  });

  it('keeps open what was on the screen before there was a summary', async () => {
    let written: TaskOversight = { status: 'generating', generated_at: '' };
    const { store } = await open({}, { 'GET /tasks/t1/events': historyOf([started(), ...span(1, '10:00:10', '10:05:00')]), 'GET /tasks/t1/oversight': () => written });
    await printed({ kind: 'turn', turn: 1 }, tool('Read', '10:01:00'));
    expect(headings()).toEqual(['▾ Turn 1']);
    written = summary('10:23:00', phase('10:01:00', 'Read the code'));
    store.put(aTask({ status: 'waiting', turns: 1, session_id: 's', updated_at: today('10:06:00') }));
    await expect.poll(headings).toEqual(['▾ Read the code']);
  });

  it('begins with the earlier attempts, folded', async () => {
    const attempt = { retired_at: today('09:00:00'), prompt: 'Greet all', status: 'failed' as const, result: 'Half of it', turns: 2, cost_usd: 0.5, failure_category: 'timeout' as const };
    const before = [event('state_change', { from: '', to: 'backlog', trigger: 'user' }, today('08:00:00')), event('state_change', { from: 'backlog', to: 'in_progress', trigger: 'user' }, today('08:10:00')), event('message', { id: 'm0', from: { kind: 'person' }, text: 'Quick' }, today('08:30:00'))];
    await open({ retry_history: [attempt], prompt: 'Greet everybody' }, { 'GET /tasks/t1/events': historyOf([...before, started()]) });
    await printed(tool('Read'));
    expect(items().slice(0, 2)).toEqual(['Greet everybody', 'Started 10:00']);
    const earlier = document.querySelector('.attempt')!;
    expect(textsIn(earlier.querySelector('summary')!)).toMatch(/^Attempt 1 Failed: Timed out 2 turns \$0\.50 .*9:00/);
    expect(earlier.compareDocumentPosition(document.querySelector('.story')!)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    await press(/^Attempt 1/);
    expect(textsIn(earlier.querySelector('.attempt__body')!)).toMatch(/^Created .*8:00.* Greet all Started .*8:10.* Quick Half of it$/);
  });

  it('is there before an agent has worked on the task', async () => {
    await open({ status: 'backlog', turns: 0 }, { 'GET /tasks/t1/events': historyOf([event('state_change', { from: '', to: 'backlog', trigger: 'user' })]) }, 'events');
    expect(items()).toEqual(['Created 10:00']);
    expect(() => control('More')).toThrow();
  });

  it('says what a task was made from that nobody has written', async () => {
    await open({ status: 'backlog', turns: 0 }, { 'GET /tasks/t1/events': historyOf([event('state_change', { from: '', to: 'backlog', trigger: 'issue' })]) }, 'events');
    expect(items()).toEqual(['Created from an issue 10:00']);
  });

  it('has the messages of other tasks and those to them, each with a link', async () => {
    const at = { kind: 'task', task: 't3', name: 'Rename the store' };
    await open({}, { 'GET /tasks/t1/events': historyOf([
      event('letter', { id: 'm2', to: at, asks: true, text: 'Is it Find now?' }), event('letter', { id: 'm2', to: at, asks: true, text: 'Is it Find now?' }),
      event('message', { id: 'm3', from: at, answers: 'm2', text: 'It is.' }), event('letter', { id: 'm4', to: { kind: 'task', task: 't4567890a' }, text: 'Thanks' }),
      event('message', { id: 'm5', from: { kind: 'wallfacer' }, text: 'It was cancelled.' }),
    ]) });
    await printed();
    expect(items()).toEqual(['Question to Rename the store 10:00', 'Answer from Rename the store 10:00', 'Message to Task t4567890 10:00', 'Message from Wallfacer 10:00']);
    expect(control('Rename the store').getAttribute('href')).toBe('/board?task=t3');
    await press(/^Message from Wallfacer/);
    expect(document.querySelector('details[open]')!.textContent).toContain('It was cancelled.');
  });

  it('says why the agent has split the work or changed that, when it did, with the names of the parts', async () => {
    const plan = [
      { turn: 1, at: today('10:05:00'), why: 'Both formats share the reader, so that comes first.', added: ['reader', 'csv'] },
      { turn: 2, at: today('10:22:00'), added: ['quotes'], changed: ['csv'], cancelled: ['excel'] },
    ];
    await open({ turns: 2, plan }, { 'GET /tasks/t1/events': historyOf(happened()) });
    await printed(...work);
    expect(items()).toEqual([
      'Started 10:00', expect.stringMatching(/^Turn 1/), 'It greets.', 'Parts: Both formats share the reader, so that comes first. 10:05', 'Shorter, please', expect.stringMatching(/^Turn 2/), 'It is shorter.', 'Parts changed 10:22', 'Waiting 10:22',
    ]);
    const [first, second] = [...document.querySelectorAll('.happened')].filter((e) => e.textContent!.includes('Parts'));
    expect(textsIn(first)).toContain('Added: reader, csv');
    expect(textsIn(second)).toContain('Changed: csv Cancelled: excel');
    expect(textsIn(second)).toContain('Added: quotes');
  });

  it('has no reason of an earlier attempt among those of the present one', async () => {
    const plan = [{ turn: 1, at: today('09:10:00'), why: 'It is large.' }, { turn: 2, at: today('10:05:00'), why: 'One is missing.' }];
    const attempt = { retired_at: today('09:30:00'), prompt: 'Greet', status: 'failed', turns: 1, cost_usd: 0 } as const;
    await open({ turns: 2, plan, retry_history: [attempt] }, { 'GET /tasks/t1/events': historyOf(happened()) });
    await printed(...work);
    expect(items().filter((i) => i.startsWith('Parts'))).toEqual(['Parts: One is missing. 10:05']);
  });

  it('has the files of a message, also when there are two without a text', async () => {
    const message = (n: string, name: string) => event('message', { id: n, from: { kind: 'person' }, text: '', files: [aKept(n, name)] });
    await open({}, { 'GET /tasks/t1/events': historyOf([message('m1', 'a.txt'), message('m2', 'b.txt')]) });
    await printed();
    expect(listed('Attachments')).toEqual(['a.txt', 'b.txt']);
  });

  it('is asked for from its last entry on while the agent works', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const all = [started(), event('system', { result: 'Set up.' })];
    const { server } = await open(going, { 'GET /tasks/t1/events': historyOf(all, 1) });
    await prints({ kind: 'system_init' }, tool('Read'));
    const asked = () => server.calls.filter((c) => c.call === 'GET /tasks/t1/events').map((c) => c.query.after);
    const times = () => server.calls.filter((c) => c.call === 'GET /tasks/t1/spans').length;
    const [first, second] = all.map((e) => String(e.id));
    expect(asked()).toEqual(['0', first]);
    expect(says()).toContain('Set up.');
    const before = times();
    await vi.advanceTimersByTimeAsync(4000);
    await settle();
    expect(asked()).toEqual(['0', first, second]);
    expect(times()).toBe(before); // nothing has happened
    all.push(event('system', { result: 'It looks around.' }));
    await vi.advanceTimersByTimeAsync(4000);
    await settle();
    expect(asked().at(-1)).toBe(second);
    expect(says()).toContain('Set up.');
    expect(says()).toContain('It looks around.');
    expect(times()).toBe(before + 1);
  });

  it('says that the summary is being written, and when it could not be', async () => {
    let written: TaskOversight = { status: 'generating', generated_at: '' };
    const { store } = await open({}, { 'GET /tasks/t1/oversight': () => written });
    await printed(tool('Read'));
    expect(says()).toContain('Writing summary…');
    written = { status: 'failed', generated_at: '', error: 'x' };
    store.put(aTask({ status: 'waiting', turns: 1, updated_at: today('10:06:00') }));
    await expect.poll(says).toContain('The summary could not be written.');
  });
});

describe('the steps', () => {
  const steps = (n: number) => Array.from({ length: n }, (_, i) => tool(`tool-${i}`));
  const drawn = () => [...document.querySelectorAll('.step__label')].map((s) => s.textContent);

  it('are one line that opens in portions, the last ones first', async () => {
    await open();
    await printed(...steps(250));
    expect(says()).toContain('250 steps');
    expect(drawn()).toEqual([]);
    document.querySelector<HTMLDetailsElement>('.chain')!.open = true;
    await settle();
    expect([drawn().length, drawn()[0], drawn().at(-1)]).toEqual([200, 'tool-50', 'tool-249']);
    await press('50 earlier');
    expect([drawn().length, drawn()[0]]).toEqual([250, 'tool-0']);
    expect(says()).not.toContain('earlier step');
  });

  it('come in portions between the words of the agent, the last ones first', async () => {
    await open();
    await printed(...steps(150).flatMap((s) => [s, { kind: 'error', text: 'No.' }]));
    expect(drawn()[0]).toBe('tool-50');
    await press('100 earlier');
    expect(drawn()[0]).toBe('tool-0');
  });

  it('are looked through when one is searched, also those that are not on the page', async () => {
    await open();
    await printed(...steps(450));
    expect(() => field('Filter steps')).toThrow();
    await inMore('Filter');
    await fill(field('Filter steps'), 'tool-7');
    expect(drawn()).toEqual(['tool-7', ...Array.from({ length: 10 }, (_, i) => `tool-7${i}`)]);
    expect(says()).toContain('11 steps of 450');
  });

  it('can be seen as the output, which can be downloaded', async () => {
    await open();
    await printed(tool('Read'));
    const saved: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) { saved.push(this.href, this.download); });
    await inMore('Download log');
    expect(saved).toEqual([expect.stringContaining('/tasks/t1/logs'), 'task-t1.log']);
    await inMore('Raw');
    const raw = FakeStream.of('/tasks/t1/logs?last');
    raw.print('all that it printed');
    raw.end();
    await settle();
    expect(panel().querySelector('pre')!.textContent).toBe('all that it printed');
  });
});

describe('the end of the steps', () => {
  const setup = (is: 'span_start' | 'span_end') => event(is, { phase: 'worktree_setup', label: 'worktree_setup' });

  it('says from the first moment what is done', async () => {
    await open(going, { 'GET /tasks/t1/events': historyOf([started(), setup('span_start')]) });
    expect(textsIn(panel())).toContain('Setting up the working copy');
  });

  it('says that the agent starts once its copy is there', async () => {
    await open(going, { 'GET /tasks/t1/events': historyOf([started(), setup('span_start'), setup('span_end')]) });
    expect(textsIn(panel())).toContain('Starting the agent');
  });

  it('names the hook that gets the copy ready', async () => {
    const hook = { phase: 'hook', label: 'npm ci' };
    await open(going, { 'GET /tasks/t1/events': historyOf([started(), setup('span_start'), setup('span_end'), event('span_start', hook)]) });
    expect(textsIn(panel())).toContain('Running npm ci');
  });

  it('says that the agent starts again, and not how long ago it finished', async () => {
    const at = (time: string) => `2026-12-29T${time}Z`;
    const resumed = event('state_change', { from: 'waiting', to: 'in_progress', trigger: 'feedback' }, at('10:05:00'));
    await open(going, { 'GET /tasks/t1/events': historyOf([event('state_change', { from: 'backlog', to: 'in_progress' }, at('10:00:00')), resumed]) });
    await prints({ kind: 'turn', turn: 1 }, { ...tool('Bash'), at: Date.parse(at('10:00:09')) }, { kind: 'result', text: 'Done.', at: Date.parse(at('10:01:00')) });
    expect(textsIn(panel())).toContain('Starting the agent');
    expect(textsIn(panel())).not.toContain('Finishing');
    await prints({ kind: 'turn' }, { kind: 'system_init', at: Date.parse(at('10:05:02')) });
    expect(textsIn(panel())).toContain('Thinking');
  });

  it('does not show on the overview what the agent said in the run before', async () => {
    const at = (time: string) => `2026-12-29T${time}Z`;
    const resumed = event('state_change', { from: 'waiting', to: 'in_progress', trigger: 'feedback' }, at('10:05:00'));
    await open(going, { 'GET /tasks/t1/events': historyOf([event('state_change', { from: 'backlog', to: 'in_progress' }, at('10:00:00')), resumed]) }, '');
    await prints({ kind: 'turn', turn: 1 }, { kind: 'assistant', text: 'The greeting is short.', at: Date.parse(at('10:00:09')) }, { ...tool('Write'), at: Date.parse(at('10:00:10')) }, { kind: 'result', text: 'Done.', at: Date.parse(at('10:01:00')) });
    expect(textsIn(panel())).toContain('Starting the agent');
    expect(says()).not.toContain('The greeting is short.');
    await prints({ kind: 'turn' }, { kind: 'assistant', text: 'Now I shorten the end.', at: Date.parse(at('10:05:02')) }, { ...tool('Edit'), at: Date.parse(at('10:05:03')) });
    expect(textsIn(panel())).toContain('Now I shorten the end.');
  });

  it('leads to a page that the agent made, from the step and from its words', async () => {
    const page = '/kept/one/pages/Release plan.html';
    const { router } = await open(going, {
      'GET /tasks/t1/events': historyOf([started()]), 'GET /pages': { pages: [{ folder: '/kept/one/pages', path: 'Release plan.html', part: false, url: '', size: 1, modified: '' }] },
    });
    await prints(
      { kind: 'tool_start', tool: { id: 'x', name: 'Write', input: { file_path: page, content: '<h1>Plan</h1>' } } }, { kind: 'tool_end', tool: { id: 'x' } },
      { kind: 'assistant', text: 'The plan is in `Release plan.html`.' }, { kind: 'tool_start', tool: { id: 'y', name: 'Bash', input: { command: 'ls' } } },
    );
    for (const link of document.querySelectorAll<HTMLElement>('.step__file, .steps a')) {
      await router.push('/board');
      link.click();
      await settle();
      expect(router.currentRoute.value.path).toBe('/artifacts');
      expect(router.currentRoute.value.query).toEqual({ file: page });
    }
    expect([...document.querySelectorAll('.step__file, .steps a')].map((el) => el.textContent)).toEqual(['Release plan.html', 'Release plan.html']);
  });

  it('says what the agent does now, and what it has said stands above', async () => {
    await open(going, { 'GET /tasks/t1/events': historyOf([started()]) });
    await prints({ kind: 'assistant', text: 'I look first.' }, { kind: 'tool_start', tool: { id: 'x', name: 'Bash', input: { command: 'go test ./...', description: 'Run the tests' } } });
    expect(textsIn(panel())).toMatch(/I look first\..*Run the tests.*go test/);
    expect(document.querySelectorAll('.step')).toHaveLength(0);
    await prints({ kind: 'tool_end', tool: { id: 'x', output: 'ok' } }, { kind: 'thinking', tokens: 249 });
    expect(document.querySelectorAll('.step')).toHaveLength(1);
    expect(textsIn(panel())).toMatch(/Thinking.*249 tokens/);
  });

  it('has the step that goes on once, in whose part of the work it is', async () => {
    const steps = [{ agent: 'impl', name: 'Implementation', turn: 1 }, ...[1, 2].map((n) => ({ agent: 'hook-review', name: `Review ${n}`, turn: n + 1 }))];
    const began = [started(), ...span(1, '10:00:10', '10:05:00'), ...[2, 3].flatMap((n) => span(n, '10:06:00'))];
    await open({ ...going, steps }, { 'GET /tasks/{id}/events': historyOf(began) });
    await prints(
      { kind: 'turn', turn: 1 }, tool('Edit'), { kind: 'turn' }, { kind: 'turn', turn: 2 }, { kind: 'system_init', session_id: 'a' }, tool('Read'),
      { kind: 'turn', turn: 3 }, { kind: 'system_init', session_id: 'b' }, { kind: 'assistant', text: 'I run the tests.' }, { kind: 'turn', turn: 2 }, tool('Grep'),
    );
    expect(headings().slice(-2)).toEqual(['▾ Review 1', '▾ Review 2']);
    const reviews = [...document.querySelectorAll('.part')].slice(-2).map((p) => textsIn(p.querySelector('.part__body')!));
    expect(reviews[0]).toContain('Read');
    expect(reviews[1]).toContain('I run the tests.');
    expect(says().match(/Grep/g)).toHaveLength(1);
  });

  it('says how many tokens the task has used so far, with those of the turns before', async () => {
    await open(going, { 'GET /tasks/t1/events': historyOf([started()]) });
    const now = () => textsIn(document.querySelector('.work-line')!);
    await prints({ kind: 'turn', turn: 1 }, tool('Read'), { kind: 'result', text: 'Done.', usage: { input_tokens: 9000, output_tokens: 500 } }, { kind: 'turn' }, tool('Edit'));
    expect(now()).toContain('9.5k tokens');
    await prints({ kind: 'used', usage: { input_tokens: 2000, cache_read_tokens: 8000 } });
    expect(now()).toContain('11.5k tokens');
    await prints({ kind: 'thinking', tokens: 500 });
    expect(now()).toMatch(/Thinking.* 12k tokens/);
  });
});

describe('the timeline', () => {
  it('shows each step once with what it cost, and what each activity has used', async () => {
    const part = (name: string, label: string, from: number, to: number) => ({ phase: name, label, started_at: new Date(from).toISOString(), ended_at: new Date(to).toISOString(), duration_ms: to - from });
    const used = { input_tokens: 1000, output_tokens: 200, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 0.42 };
    await open({ status: 'done', usage_breakdown: { implementation: used } }, {
      'GET /tasks/t1/spans': { spans: [part('agent_turn', 'implementation_1', 1000, 61_000), part('commit', 'cleanup', 70_000, 71_000), part('worktree_cleanup', 'worktree_cleanup', 70_000, 71_000)] },
      'GET /tasks/t1/turn-usage': [{ turn: 1, timestamp: new Date(61_000).toISOString(), cost_usd: 0.42, sub_agent: 'implementation' }],
    });
    await press('Timeline');
    expect([...document.querySelectorAll('.timeline li')].map((li) => [...li.querySelectorAll('span')].map((s) => s.textContent!.trim()).filter(Boolean))).toEqual([['Turn 1', '1m', '$0.42'], ['Cleanup', '1s']]);
    expect(textsIn(document.querySelector('[aria-label="Usage"] tbody')!)).toBe('Implementation 1k 0 200 $0.42');
  });

  it('says so when it could not be loaded', async () => {
    await open({}, { 'GET /tasks/t1/spans': new Refusal(500, 'The file is damaged.') });
    await press('Timeline');
    expect(says()).toContain('The timeline could not be loaded. The file is damaged.');
  });
});
