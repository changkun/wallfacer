import { expect, test } from 'vitest';
import type { TaskEvent, TaskRecord, TurnUsageRecord } from '../../api/types';
import type { EventType, OversightPhase, TaskOversight } from '../../api/types.gen';
import { aTask } from '../../../tests/task';
import type { ActivityRow } from '../../steps/events';
import type { TurnDone } from '../../steps/turns';
import { storyOf, type Item } from './story';

const T = Date.parse('2026-12-25T10:00:00Z');
const at = (s: number) => new Date(T + s * 1000).toISOString();
const event = (s: number, event_type: EventType, data: unknown): TaskEvent => ({ id: 0, task_id: 't1', event_type, data, created_at: at(s) });
const to = (s: number, from: string, status: string, trigger = 'user') => event(s, 'state_change', { from, to: status, trigger });
const wrote = (s: number, text: string) => event(s, 'message', { id: `m${s}`, from: { kind: 'person' }, text });
const span = (s: number, until: number, n: number, ...during: TaskEvent[]) => [
  event(s, 'span_start', { phase: 'agent_turn', label: `implementation_${n}` }), ...during, event(until, 'span_end', { phase: 'agent_turn', label: `implementation_${n}` }),
];
const testing = (s: number, until: number, n: number) => span(s, until, n).map((e) => ({ ...e, data: { phase: 'agent_turn', label: `test_${n}` } }));
const did = (label: string, s?: number): ActivityRow => ({ kind: 'tool', label, from: s === undefined ? undefined : T + s * 1000, to: s === undefined ? undefined : T + (s + 1) * 1000 });
const turn = (number: number, answer: string, ...rows: ActivityRow[]): TurnDone => ({ number, rows, answer });
const phase = (s: number, title: string, of?: number): OversightPhase => ({ timestamp: at(s), turn: of, title, summary: `About: ${title}` });
const summary = (s: number, ...phases: OversightPhase[]): TaskOversight => ({ status: 'ready', generated_at: at(s), phases });

/** As the server numbers them, in their order. */
const numbered = (events: TaskEvent[]) => events.map((e, i) => ({ ...e, id: i + 1 }));

const drawn = (item: Item) => {
  if (item.kind === 'entry') return item.entry.person ? `“${item.entry.body}”` : item.entry.text;
  if (item.kind === 'answer') return `Agent: ${item.text}`;
  const inside = item.parts.flatMap((p) => ('rows' in p ? p.rows.map((r) => r.summary ?? r.label) : [`(${p.entry.text})`]));
  return `${item.told ? '+' : '-'} ${item.title}: ${inside.join(', ')}`;
};
const story = (events: TaskEvent[], turns: TurnDone[], { over = {}, ...more }: Partial<Omit<Parameters<typeof storyOf>[0], 'task'>> & { over?: Partial<TaskRecord> } = {}) =>
  storyOf({ task: aTask({ status: 'waiting', ...over }) as TaskRecord, events: numbered(events), turns, usage: [], working: false, ...more });
const told = (...args: Parameters<typeof story>) => story(...args).map(drawn);

/** Two turns, with a message of the person between them. */
const events = () => [
  to(0, '', 'backlog'), to(5, 'backlog', 'in_progress'), ...span(10, 60, 1), to(61, 'in_progress', 'waiting', 'system'),
  to(99, 'waiting', 'in_progress', 'feedback'), wrote(100, 'Shorter'), ...span(110, 140, 2), to(141, 'in_progress', 'waiting', 'system'),
];
const turns = [turn(1, 'Built it.', did('read', 11), did('write', 30), did('test', 40)), turn(2, 'It is shorter.', did('cut', 111))];

test('what happened, what the person wrote and what the agent said stand in their order, around the steps', () => {
  expect(told(events(), turns)).toEqual([
    'Started', '- Turn 1: read, write, test', 'Agent: Built it.', '“Shorter”', '- Turn 2: cut', 'Agent: It is shorter.', 'Waiting',
  ]);
});

test('begins with what was asked, once, and not before the agent has begun', () => {
  const asks = { over: { prompt: 'Say hello' } };
  const again = [...events(), to(150, 'waiting', 'committing'), to(151, 'committing', 'done', 'system'), to(160, 'done', 'in_progress', 'feedback'), wrote(161, 'Louder')];
  expect(told(again, turns, asks).slice(0, 3)).toEqual(['“Say hello”', 'Started', '- Turn 1: read, write, test']);
  expect(told(again, turns, asks).filter((x) => x.startsWith('“'))).toEqual(['“Say hello”', '“Shorter”', '“Louder”']);
  expect(told([to(0, '', 'backlog', 'issue'), to(5, 'backlog', 'in_progress')], [], asks)).toEqual(['Created from an issue', '“Say hello”', 'Started']);
  expect(told([to(0, '', 'in_progress', 'system')], [], asks)).toEqual(['“Say hello”', 'Started']); // a part of a task
  expect(told([to(0, '', 'backlog')], [], asks)).toEqual(['Created']);
});

test('a task that is closed without a change tells of no merge', () => {
  const closed = [...events(), to(150, 'waiting', 'committing'), to(151, 'committing', 'done', 'system')];
  expect(told(closed, turns, { over: { status: 'done' } }).slice(-2)).toEqual(['Merge started', 'Done']);
  expect(told(closed, turns, { over: { status: 'done', unchanged: true } }).slice(-2)).toEqual(['Agent: It is shorter.', 'Done']);
});

test('the phases of the summary are the headings of the steps that they are about', () => {
  expect(told(events(), turns, { work: summary(150, phase(11, 'Look', 1), phase(30, 'Build', 1), phase(111, 'Shorten', 2)) })).toEqual([
    'Started', '+ Look: read', '+ Build: write, test', 'Agent: Built it.', '“Shorter”', '+ Shorten: cut', 'Agent: It is shorter.', 'Waiting',
  ]);
});

test('a thought belongs to the phase of what follows it', () => {
  const thought: ActivityRow = { ...did('think', 25), kind: 'thinking' };
  const all = [turn(1, '', did('read', 11), thought, did('write', 30))];
  expect(told([...span(10, 60, 1)], all, { work: summary(70, phase(11, 'Look', 1), phase(30, 'Build', 1)) })).toEqual(['+ Look: read', '+ Build: think, write']);
});

test('a phase ends where the person writes, and what follows has the name of its turn', () => {
  expect(told(events(), turns, { work: summary(150, phase(11, 'All of it', 1)) }).slice(1, 5)).toEqual(['+ All of it: read, write, test', 'Agent: Built it.', '“Shorter”', '+ Turn 2: cut']);
});

test('a phase goes on in the next turn when nothing happened in between', () => {
  const both = [to(5, 'backlog', 'in_progress'), ...span(10, 60, 1), ...span(60, 90, 2)];
  expect(told(both, [turn(1, 'Half.', did('a', 11)), turn(2, 'Done.', did('b', 61))], { work: summary(99, phase(11, 'Build', 1)) })).toEqual(['Started', '+ Build: a, Half., b', 'Agent: Done.']);
});

test('steps after the summary was written have the name of their turn', () => {
  const going = [to(5, 'backlog', 'in_progress'), event(10, 'span_start', { phase: 'agent_turn', label: 'implementation_1' })];
  expect(told(going, [turn(1, 'And now', did('a', 11), did('b', 50))], { work: summary(30, phase(11, 'Look', 1)), working: true })).toEqual(['Started', '+ Look: a', '- Turn 1: b, And now']);
});

test('steps that no phase can claim stand under their turn: the phases of earlier versions have the time of the turn', () => {
  expect(told(events().slice(0, 5), [turns[0]], { work: summary(70, phase(10, 'Look'), phase(10, 'Build')) }).slice(1)).toEqual(['+ Look: ', '+ Build: ', '+ Turn 1: read, write, test', 'Agent: Built it.', 'Waiting']);
});

test('a test has its own summary, and its report stands with its steps', () => {
  const tested = [...span(10, 60, 1), to(61, 'in_progress', 'waiting', 'system'), to(70, 'waiting', 'in_progress', 'auto_test'), ...testing(71, 90, 2), to(91, 'in_progress', 'waiting', 'system')];
  const all = [turn(1, 'Built it.', did('write', 11)), turn(2, 'It works.', did('try', 72))];
  const work = summary(65, phase(11, 'Build', 1));
  expect(told(tested, all, { work })).toEqual(['+ Build: write', 'Agent: Built it.', 'Test started by automation', '- Test: try, It works.', 'Waiting']);
  expect(told(tested, all, { work: summary(95, phase(11, 'Build', 1), phase(72, 'Try', 2)), tests: summary(95, phase(72, 'Start it', 2)) })[3]).toBe('+ Start it: try, It works.');
});

test('what happened during a turn stands between its steps, or above the heading that comes next', () => {
  const asked = event(12, 'letter', { id: 'l1', to: { kind: 'task', task: 't2', name: 'Other' }, asks: true, text: 'Which one?' });
  const noted = event(35, 'system', { result: 'Updated from main.' });
  const during = [...span(10, 60, 1, asked, noted)];
  expect(told(during, [turns[0]])).toEqual(['- Turn 1: read, (Question to), write, (Updated from main.), test', 'Agent: Built it.']);
  expect(told(during, [turns[0]], { work: summary(70, phase(11, 'Look', 1), phase(30, 'Build', 1)) })).toEqual(['+ Look: read', 'Question to', '+ Build: write, (Updated from main.), test', 'Agent: Built it.']);
});

test('the end says why, where the agent did not finish', () => {
  const end = (status: 'waiting' | 'failed', failure_category?: 'stopped' | 'timeout') => told([...span(10, 60, 1), to(61, 'in_progress', status, 'system')], [turns[0]], { over: { status, failure_category } }).at(-1);
  expect([end('waiting'), end('waiting', 'stopped'), end('failed', 'timeout'), end('failed')]).toEqual(['Waiting', 'Stopped', 'Failed: Timed out', 'Failed']);
});

test('an error that is among the steps is not said again', () => {
  const failed = (error: string) => told([...span(10, 60, 1), event(61, 'error', { error })], [turn(1, '', did('a', 11), { kind: 'problem', label: 'Error', error: 'No access.' })]);
  expect(failed('No access.')).toEqual(['- Turn 1: a, Error']);
  expect(failed('exit status 1')).toEqual(['- Turn 1: a, Error', 'exit status 1']);
});

test('a turn whose steps were not kept has its answer', () => {
  expect(told([...span(10, 60, 1), event(61, 'output', { result: 'Built it.' })], [])).toEqual(['- Turn 1: ', 'Agent: Built it.']);
});

test('steps stand there before the history tells of their turn', () => {
  expect(told([to(5, 'backlog', 'in_progress')], [turn(1, '', did('a', 11))], { working: true })).toEqual(['Started', '- Turn 1: a']);
});

test('in a workflow the agent names its turn, and what it hands on stands with its steps', () => {
  const steps = [{ agent: 'writer', name: 'Writer', turn: 1 }, { agent: 'checker', name: 'Checker', turn: 2 }];
  expect(told([...span(10, 60, 1), ...span(60, 90, 2)], [turn(1, 'Look at a.go.', did('a', 11)), turn(2, 'Fine.', did('b', 61))], { over: { steps } }))
    .toEqual(['- Writer: a, Look at a.go.', '- Checker: b', 'Agent: Fine.']);
});

test('the agent of a hook reports among its steps, and the answer to the person stays the one of the work', () => {
  const steps = [{ agent: 'impl', name: 'Implementation', turn: 1 }, { agent: 'hook-a1', name: 'Look for leaks', turn: 2 }];
  expect(told([...span(10, 60, 1), ...span(60, 90, 2)], [turn(1, 'Built it.', did('a', 11)), turn(2, 'It leaks.', did('b', 61))], { over: { steps } }))
    .toEqual(['- Turn 1: a', 'Agent: Built it.', '+ Look for leaks: b, It leaks.']);
});

test('reviewers who work at once stand by their numbers, and no phase of the work is theirs', () => {
  const steps = [{ agent: 'impl', name: 'Implementation', turn: 1 }, ...[1, 2, 3].map((n) => ({ agent: 'hook-review', name: `Review ${n}`, turn: n + 1 }))];
  const begin = (s: number, n: number) => span(s, s, n)[0];
  const end = (s: number, n: number) => span(s, s, n)[1];
  const events = [...span(10, 60, 1), to(61, 'in_progress', 'waiting', 'system'), to(70, 'waiting', 'in_progress'), begin(71, 4), begin(71, 2), begin(71, 3), end(80, 3), end(85, 4), end(90, 2)];
  const all = [turn(1, 'Built it.', did('a', 11)), turn(2, 'Passed', did('b', 72)), turn(3, 'Passed', did('c', 73)), turn(4, 'Passed', did('d', 74))];
  const work = summary(95, phase(11, 'Build', 1), phase(72, 'Checked it again', 2)); // as an earlier version wrote it
  expect(told(events, all, { over: { steps }, work })).toEqual(['+ Build: a', 'Agent: Built it.', 'Resumed', '+ Review 1: b, Passed', '+ Review 2: c, Passed', '+ Review 3: d, Passed']);
  expect(told(events.slice(0, 5), all.slice(0, 2), { over: { steps, status: 'in_progress' }, work, working: true }).at(-1)).toMatch(/^- Review/);
});

test('reviewers who still work are open, each with their steps, and one who has ended is folded', () => {
  const steps = [{ agent: 'impl', name: 'Implementation', turn: 1 }, ...[1, 2, 3].map((n) => ({ agent: 'hook-review', name: `Review ${n}`, turn: n + 1 }))];
  const events = [...span(10, 60, 1), to(70, 'waiting', 'in_progress'), ...[2, 3, 4].map((n) => span(71, 71, n)[0]), span(71, 80, 3)[1]];
  const all = [turn(1, 'Built it.', did('a', 11)), turn(2, '', did('b', 72)), turn(3, 'Passed', did('c', 73)), turn(4, '', did('d', 74))];
  const more = { over: { steps, status: 'in_progress' as const }, work: summary(65, phase(11, 'Build', 1)), working: true };
  expect(told(events, all, more)).toEqual(['+ Build: a', 'Agent: Built it.', 'Resumed', '- Review 1: b', '+ Review 2: c, Passed', '- Review 3: d']);
  expect(story(events, all, more).flatMap((s) => (s.kind === 'section' ? [!!s.ms] : []))).toEqual([true, false, true, false]);
});

test('a reviewer who is asked again in a debate has all of it in one turn', () => {
  const steps = [{ agent: 'impl', name: 'Implementation', turn: 1 }, { agent: 'hook-review', name: 'Review', turn: 2 }];
  const debate = [...span(10, 60, 1), ...span(60, 70, 2), ...span(80, 90, 2)];
  const review = turn(2, 'It leaks.', did('b', 61), did('c', 81));
  const usage = [{ turn: 2, sub_agent: 'review', cost_usd: 0.4, timestamp: at(90) }] as TurnUsageRecord[];
  expect(told(debate, [turn(1, 'Built it.', did('a', 11)), review], { over: { steps } })).toEqual(['- Turn 1: a', 'Agent: Built it.', '+ Review: b, c, It leaks.']);
  expect(story(debate, [review], { over: { steps }, usage }).flatMap((s) => (s.kind === 'section' && s.title === 'Review' ? [[s.ms, s.cost]] : []))).toEqual([[29_000, 0.4]]);
});

test('in a workflow a phase names the agent that worked on it', () => {
  const steps = [{ agent: 'writer', name: 'Writer', turn: 1 }, { agent: 'checker', name: 'Checker', turn: 2 }];
  const names = (over: Partial<TaskRecord>) => story([...span(10, 60, 1), ...span(60, 90, 2)], [turn(1, '', did('a', 11)), turn(2, '', did('b', 61))], { over, work: summary(99, phase(11, 'Build', 1)) })
    .flatMap((s) => (s.kind === 'section' ? [[s.title, s.agent]] : []));
  expect(names({ steps })[0]).toEqual(['Build', 'Writer']);
  expect(names({})[0]).toEqual(['Build', '']);
});

test('a heading has when it began and how long it took, and what it cost where it is a whole turn', () => {
  const usage = [1, 2].map((n): TurnUsageRecord => ({ turn: n, timestamp: at(60 * n), cost_usd: n / 10, input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_tokens: 0, sub_agent: 'implementation' }));
  const facts = (more: Parameters<typeof story>[2]) => story(events(), turns, { usage, ...more }).flatMap((s) => (s.kind === 'section' ? [[s.title, (s.at - T) / 1000, s.ms && s.ms / 1000, s.cost]] : []));
  expect(facts({})).toEqual([['Turn 1', 11, 49, 0.1], ['Turn 2', 111, 29, 0.2]]);
  expect(facts({ work: summary(150, phase(11, 'Look', 1), phase(30, 'Build', 1), phase(111, 'Shorten', 2)) })).toEqual([['Look', 11, 1, undefined], ['Build', 30, 30, undefined], ['Shorten', 111, 29, 0.2]]);
  expect(facts({ working: true }).at(-1)).toEqual(['Turn 2', 111, undefined, 0.2]);
});
