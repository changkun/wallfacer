import { describe, expect, it } from 'vitest';
import type { EventType, TaskEvent } from '../../api/types.gen';
import { aTask } from '../../../tests/task';
import { answersOf, attemptStart, entriesOf, runStart } from './events';

let id = 0;
const event = (event_type: EventType, data: unknown): TaskEvent => {
  id++;
  return { id, task_id: 't1', event_type, data, created_at: new Date(Date.UTC(2026, 11, 25, 10, 0, id)).toISOString() };
};
const to = (from: string, status: string, trigger = 'user') => event('state_change', { from, to: status, trigger });
const turn = (label: string) => event('span_start', { phase: 'agent_turn', label });
const said = (events: TaskEvent[]) => entriesOf(events).reverse().map((e) => e.text + (e.body ? `: ${e.body}` : ''));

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
      'Created', 'Started by automation', 'The agent answered: Which port?', 'The agent stopped and the task waits for you', 'Message to the agent: Port 80\n\n**Comment 1** on `a.go`',
      'Work went on with the message', 'The agent answered: Built it.', 'The agent stopped and the task waits for you', 'A test was started by automation',
      'The test agent answered: All good. PASS', 'The agent stopped and the task waits for you', 'Accepted by automation', 'Done',
    ]);
  });

  it('says how accepted work fared', () => {
    expect(said([
      to('waiting', 'committing'), to('committing', 'in_progress', 'feedback'), to('in_progress', 'committing', 'system'), to('committing', 'waiting', 'system'),
      to('waiting', 'committing'), to('committing', 'waiting'),
    ])).toEqual([
      'Accepted', 'The work did not land yet, and the agent goes on with it', 'Accepted', 'The work did not land, and the task waits for you', 'Accepted', 'Taken out of the line',
    ]);
  });

  it('shows what the server says itself, a problem, and the runs of a routine', () => {
    expect(said([
      event('system', { result: 'Test verification started', test_prompt: 'long' }), event('system', { message: 'The cost limit of $1.00 is reached: the task has cost $1.20.' }),
      event('error', { error: 'exit status 1' }), event('system', { kind: 'routine:fired', instance: 'x' }), event('prompt_round', { new_prompt: 'x' }),
      event('system', { source: 'agentgraph', agent: 'lead', result: 'delegated' }), event('system', { kind: 'something:new' }),
    ])).toEqual([
      'A test was started', 'The cost limit of $1.00 is reached: the task has cost $1.20.', 'A problem: exit status 1', 'The routine started a task', 'The prompt was changed in a chat',
    ]);
  });

  it('shows each message to the agent once, also when it was given to it again', () => {
    const message = { id: 'm1', from: { kind: 'person' }, text: 'Port 80' };
    expect(said([
      event('feedback', { message: 'Of an earlier version' }), event('message', message), event('output', { result: 'Interrupted' }), event('message', message),
      event('message', { id: 'm2', from: { kind: 'wallfacer' }, about: 'test', text: 'It does not start' }),
      event('message', { id: 'm3', from: { kind: 'wallfacer' }, about: 'conflict', text: 'a.go' }),
    ])).toEqual([
      'Message to the agent: Of an earlier version', 'Message to the agent: Port 80', 'The agent answered: Interrupted',
      'The agent was told what the test found: It does not start', 'The agent was asked to resolve a conflict: a.go',
    ]);
  });

  it('says that a test began, and not that the work went on', () => {
    const begun = event('system', { result: 'Test verification started', test_prompt: 'long' });
    expect(said([to('waiting', 'in_progress'), begun])).toEqual(['A test was started']);
    expect(said([to('waiting', 'in_progress', 'auto_test'), begun])).toEqual(['A test was started by automation']);
    expect(said([to('waiting', 'in_progress')])).toEqual(['Work went on']);
  });

  it('writes what is reported over and over once, with the time of the last', () => {
    const [a, b] = [event('system', { result: 'Auto-syncing.' }), event('system', { result: 'Auto-syncing.' })];
    expect(entriesOf([a, b])).toMatchObject([{ text: 'Auto-syncing.', at: b.created_at }]);
  });
});

describe('the answers of a task', () => {
  it('are told apart by the turn they were given in', () => {
    expect(answersOf([
      turn('implementation_1'), event('output', { result: 'one' }), turn('test_2'), event('output', { result: 'tested' }),
      event('output', { source: 'agentgraph', result: 'inner' }), turn('implementation_3'), event('output', { result: 'two', stop_reason: 'max_tokens' }),
    ]).map((a) => [a.text, a.test, a.cut])).toEqual([['one', false, false], ['tested', true, false], ['two', false, true]]);
  });
});

it('knows when the present run and the present attempt began', () => {
  const start = to('waiting', 'in_progress', 'feedback');
  expect(runStart([to('backlog', 'in_progress'), start, to('in_progress', 'waiting')])).toBe(Date.parse(start.created_at));
  expect(runStart([])).toBeNaN();
  expect(attemptStart(aTask())).toBe(0);
  const retired = { prompt: '', status: 'failed' as const, turns: 1, cost_usd: 0 };
  expect(attemptStart(aTask({ retry_history: [{ ...retired, retired_at: '2026-12-01T00:00:00Z' }, { ...retired, retired_at: '2026-12-02T00:00:00Z' }] })))
    .toBe(Date.parse('2026-12-02T00:00:00Z'));
});
