import { describe, expect, it } from 'vitest';
import type { EventType, TaskEvent } from '../../api/types.gen';
import { aTask } from '../../../tests/task';
import { answersOf, attemptStart, entriesOf, nowOf, resultOf } from './events';

let id = 0;
const event = (event_type: EventType, data: unknown): TaskEvent => {
  id++;
  return { id, task_id: 't1', event_type, data, created_at: new Date(Date.UTC(2026, 11, 25, 10, 0, id)).toISOString() };
};
const to = (from: string, status: string, trigger = 'user') => event('state_change', { from, to: status, trigger });
const turn = (label: string) => event('span_start', { phase: 'agent_turn', label });
const said = (events: TaskEvent[]) => entriesOf(events).map((e) => e.text + (e.body ? `: ${e.body}` : ''));

describe('the history of a task', () => {
  it('says what happened, and never prints a value of the server', () => {
    expect(said([
      to('', 'backlog'), to('backlog', 'in_progress', 'auto_promote'), turn('implementation_1'),
      event('output', { result: 'Which port?', stop_reason: 'end_turn' }), event('span_end', { phase: 'agent_turn', label: 'implementation_1' }),
      to('in_progress', 'waiting', 'system'), event('message', { id: 'm1', from: { kind: 'person' }, text: 'Port 80', comments: [{ no: 1, thread: 'c1', words: '**Comment 1** on `a.go`' }] }), to('waiting', 'in_progress', 'feedback'),
      event('output', { stderr_file: 'turn-0002.stderr.txt', turn: '2' }), turn('implementation_2'), event('output', { result: 'Built it.' }),
      to('in_progress', 'waiting', 'system'), to('waiting', 'in_progress', 'auto_test'), turn('test_3'), event('output', { result: 'All good. PASS' }),
      to('in_progress', 'waiting', 'system'), to('waiting', 'committing', 'auto_submit'), to('committing', 'done', 'system'),
    ])).toEqual([
      'Created', 'Started by automation', 'Waiting', 'Message to the agent: Port 80\n\n**Comment 1** on `a.go`',
      'Resumed with a message', 'Waiting', 'Test started by automation', 'Waiting', 'Merge started by automation', 'Done',
    ]);
  });

  it('says how accepted work fared', () => {
    expect(said([
      to('waiting', 'committing'), to('committing', 'in_progress', 'feedback'), to('in_progress', 'committing', 'system'), to('committing', 'waiting', 'system'),
      to('waiting', 'committing'), to('committing', 'waiting'),
    ])).toEqual([
      'Merge started', 'Not merged yet, the agent continues', 'Merge started', 'Not merged', 'Merge started', 'Removed from the queue',
    ]);
  });

  it('shows what the server says itself, a problem, and the runs of a routine', () => {
    expect(said([
      event('system', { result: 'Test verification started', test_prompt: 'long' }), event('system', { message: 'The cost limit of $1.00 is reached: the task has cost $1.20.' }), event('system', { result: '`make check` fails.' }),
      event('error', { error: 'exit status 1' }), event('system', { kind: 'routine:fired', instance: 'x' }), event('prompt_round', { new_prompt: 'x' }),
      event('system', { source: 'agentgraph', agent: 'lead', result: 'delegated' }), event('system', { kind: 'something:new' }),
    ])).toEqual([
      'Test started', 'The cost limit of $1.00 is reached: the task has cost $1.20.', 'make check fails.', 'exit status 1', 'Task started', 'Prompt changed in a chat',
    ]);
  });

  it('has an error as a sentence, apart from what a program has printed', () => {
    const shown = (error: object) => entriesOf([event('error', error)]).map(({ text, body, printed }) => ({ text, body, printed }));
    expect(shown({ error: 'The agent exited with code 3.', detail: 'segfault\n*at* 0x1' })).toEqual([{ text: 'The agent exited with code 3.', body: 'segfault\n*at* 0x1', printed: true }]);
    expect(shown({ error: '`make check` fails with the work on main of tally.' })).toEqual([{ text: 'make check fails with the work on main of tally.', body: undefined, printed: undefined }]);
    // As earlier versions wrote it.
    expect(shown({ error: 'impl: exit code 1: stderr=a\nb' })).toEqual([{ text: 'Error', body: 'impl: exit code 1: stderr=a\nb', printed: true }]);
  });

  it('shows each message to the agent once, also when it was given to it again', () => {
    const message = { id: 'm1', from: { kind: 'person' }, text: 'Port 80' };
    expect(said([
      event('message', message), event('output', { result: 'Interrupted' }), event('message', message),
      event('message', { id: 'm2', from: { kind: 'wallfacer' }, about: 'test', text: 'It does not start' }),
      event('message', { id: 'm3', from: { kind: 'wallfacer' }, about: 'conflict', text: 'a.go' }),
      event('message', { id: 'm4', from: { kind: 'wallfacer' }, about: 'parts', text: 'import is done.' }),
      event('message', { id: 'm5', from: { kind: 'wallfacer' }, about: 'merge', text: 'b.go' }),
    ])).toEqual([
      'Message to the agent: Port 80', 'Test report sent to the agent: It does not start', 'Agent asked to resolve a conflict: a.go',
      'Progress of the parts sent to the agent: import is done.', 'Merge problem sent to the agent: b.go',
    ]);
  });

  it('says that a test began, and not that the work went on', () => {
    const begun = event('system', { result: 'Test verification started', test_prompt: 'long' });
    expect(said([to('waiting', 'in_progress'), begun])).toEqual(['Test started']);
    expect(said([to('waiting', 'in_progress', 'auto_test'), begun])).toEqual(['Test started by automation']);
    expect(said([to('waiting', 'in_progress')])).toEqual(['Resumed']);
  });

  it('writes what is reported over and over once, with the time of the last', () => {
    const [a, b] = [event('system', { result: 'Auto-syncing.' }), event('system', { result: 'Auto-syncing.' })];
    expect(entriesOf([a, b])).toMatchObject([{ text: 'Auto-syncing.', at: b.created_at }]);
    // In another turn it is another time.
    expect(entriesOf([a, turn('implementation_2'), b])).toHaveLength(2);
  });
});

describe('the answers of a task', () => {
  it('are told apart by the turn they were given in', () => {
    expect(answersOf([
      turn('implementation_1'), event('output', { result: 'one' }), turn('test_2'), event('output', { result: 'tested' }),
      event('output', { source: 'agentgraph', result: 'inner' }), turn('implementation_3'), event('output', { result: 'two', stop_reason: 'max_tokens' }),
    ]).map((a) => [a.text, a.test, a.cut])).toEqual([['one', false, false], ['tested', true, false], ['two', false, true]]);
  });

  it('are of a test also where an agent of a workflow has tested', () => {
    const events = [turn('implementation_1'), event('output', { result: 'Built it.' }), turn('implementation_2'), event('output', { result: 'All good.' })];
    const steps = [{ agent: 'impl', turn: 1 }, { agent: 'test', turn: 2 }];
    expect(answersOf(events, steps).map((a) => a.test)).toEqual([false, true]);
    expect(resultOf(events, steps)?.text).toBe('Built it.');
  });

  it('are the result of the work only where they are about it', () => {
    const run = (result: string, ...given: object[]) => [to('waiting', 'in_progress'), ...given.map((m) => event('message', m)), turn('implementation_2'), event('output', { result }), to('in_progress', 'waiting')];
    const wallfacer = { kind: 'wallfacer' };
    const built = run('Built it.', { from: { kind: 'person' }, text: 'Port 80' });
    const result = (...events: TaskEvent[][]) => resultOf(events.flat())?.text;
    expect(result(built, run('Rebased onto trunk.', { from: wallfacer, about: 'conflict' }, { from: wallfacer, about: 'files' }))).toBe('Built it.');
    expect(result(built, run('Rebased onto the other parts.', { from: wallfacer, about: 'merge' }))).toBe('Built it.');
    expect(result(built, run('Removed an import.', { from: wallfacer, about: 'check' }), run('The store keeps its name.', { from: { kind: 'task' }, aside: true }))).toBe('Built it.');
    // What was asked for besides, and what follows, counts.
    expect(result(built, run('Rebased, on port 81.', { from: wallfacer, about: 'conflict' }, { from: { kind: 'person' }, text: 'Port 81' }))).toBe('Rebased, on port 81.');
    expect(result(built, run('Rebased.', { from: wallfacer, about: 'conflict' }), run('Went on.'))).toBe('Went on.');
  });
});

it('knows what a task at work is at, which is the start of its run until its agent says something', () => {
  const start = to('waiting', 'in_progress', 'feedback');
  const began = Date.parse(start.created_at);
  const at = (since: number, status: 'in_progress' | 'committing' = 'in_progress') => nowOf({ status }, [to('backlog', 'in_progress'), start], { what: 'Reading a.go', since }).what;
  expect([at(began - 1), at(began + 1), at(began + 1, 'committing')]).toEqual(['Starting the agent', 'Reading a.go', 'Committing the changes']);
});

it('knows when the present attempt began', () => {
  expect(attemptStart(aTask())).toBe(0);
  const retired = { prompt: '', status: 'failed' as const, turns: 1, cost_usd: 0 };
  expect(attemptStart(aTask({ retry_history: [{ ...retired, retired_at: '2026-12-01T00:00:00Z' }, { ...retired, retired_at: '2026-12-02T00:00:00Z' }] })))
    .toBe(Date.parse('2026-12-02T00:00:00Z'));
});
