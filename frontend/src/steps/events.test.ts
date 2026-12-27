import { describe, it, expect } from 'vitest';
import type { AgentEvent } from '../api/types';
import { createEventReader } from './events';

const lines = (...events: AgentEvent[]) => events.map((e) => JSON.stringify(e)).join('\n');

/** The events of an agent that have arrived in one piece. */
function read(...events: AgentEvent[]) {
  const reader = createEventReader();
  reader.push(lines(...events));
  reader.finalize();
  return { rows: reader.rows(), answer: reader.answer() };
}

const init: AgentEvent = { kind: 'system_init' };
const says = (text: string): AgentEvent => ({ kind: 'assistant', text });
const uses = (name: string, input: unknown, id?: string): AgentEvent => ({ kind: 'tool_start', tool: { id, name, input } });
const ended = (id: string, error?: string): AgentEvent => ({ kind: 'tool_end', tool: { id, error } });

describe('the steps', () => {
  it('say what a tool is used for', () => {
    const cases: [unknown, object][] = [
      // The words of the agent, and under them what it does.
      [{ command: 'find . -name Makefile', description: 'Find build files' }, { summary: 'Find build files', preview: 'find . -name Makefile' }],
      // A command is what it does already.
      [{ command: 'ls' }, { summary: 'ls' }],
      [{ cmd: 'make\n  test' }, { summary: 'make test' }],
      // A file by its name, and under it where it is.
      [{ file_path: '/work/app/main.go' }, { summary: 'main.go', preview: '/work/app/main.go', path: '/work/app/main.go' }],
      [{ filePath: 'main.go' }, { summary: 'main.go', path: 'main.go' }],
      // What it looks for, not where.
      [{ pattern: 'TODO', path: 'src' }, { summary: 'TODO' }],
      // A tool of somebody else, by its first value.
      [{ channel: '', id: 7 }, { summary: '7' }],
      [{ of: { a: 1 } }, { summary: '{"of":{"a":1}}' }],
      ['*** Begin Patch', { summary: '*** Begin Patch' }],
      [undefined, {}],
    ];
    for (const [input, want] of cases) {
      const { rows } = read(uses('Tool', input));
      const { detail, ...row } = rows[0];
      expect([rows.length, row], JSON.stringify(input)).toEqual([1, { kind: 'tool', label: 'Tool', ...want }]);
      expect(detail, JSON.stringify(input)).toBe(typeof input === 'string' ? input : JSON.stringify(input, null, 2));
    }
  });

  it('are one for a tool that starts and ends, and for one that only ends', () => {
    expect(read(uses('Edit', { file_path: 'a.ts' }, 'x'), ended('x')).rows.map((r) => r.label)).toEqual(['Edit']);
    expect(read({ kind: 'tool_end', tool: { id: 'x', name: 'Bash', input: { command: 'ls' } } }).rows.map((r) => r.summary)).toEqual(['ls']);
  });

  it('show what went wrong with a tool', () => {
    const { rows } = read(uses('Bash', { command: 'boom' }, 'x'), ended('x', 'exit 1'), ended('unknown', 'gone'));
    expect(rows.map((r) => [r.kind, r.summary])).toEqual([['tool', 'boom'], ['tool_result', 'exit 1'], ['tool_result', 'gone']]);
    expect(rows[1]).toMatchObject({ label: 'error', defaultOpen: true });
  });

  it('keep a long thought whole and leave out an empty one', () => {
    const long = 'x'.repeat(400);
    const { rows } = read({ kind: 'thinking', text: long }, { kind: 'thinking', text: ' ' }, { kind: 'thinking', text: 'short' });
    expect(rows.map((r) => [r.kind, r.detail])).toEqual([['thinking', long], ['thinking', undefined]]);
  });

  it('show once why the agent failed, though it may say it twice', () => {
    const { rows, answer } = read(says('First I look.'), { kind: 'error', text: 'No credit left.' }, { kind: 'error', text: 'No credit left.' });
    expect(rows.map((r) => [r.kind, r.summary])).toEqual([['text', 'First I look.'], ['system', 'No credit left.']]);
    expect(rows[1].defaultOpen).toBe(true);
    expect(answer).toBe('');
    expect(read({ kind: 'error' }).rows[0].summary).toBe('The agent failed without saying why.');
  });
});

describe('the answer', () => {
  it('is what the agent says after the last step', () => {
    const { rows, answer } = read(says('Let me look.'), uses('Bash', { command: 'ls' }), says('One file.'), says('It is empty.'), { kind: 'result', text: 'It is empty.' });
    expect(rows.map((r) => [r.kind, r.summary])).toEqual([['text', 'Let me look.'], ['tool', 'ls']]);
    expect(answer).toBe('One file.\n\nIt is empty.');
  });

  it('names the comments that it is about', () => {
    const { answer } = read(says('Done.\n\n--- comment 1\nRenamed it.\n--- Comment 2:\nLeft it, because it is public.'));
    expect(answer).toBe('Done.\n\n\n**Comment 1**\n\nRenamed it.\n\n**Comment 2**\n\nLeft it, because it is public.');
  });

  it('is the result of an agent that says nothing before it', () => {
    expect(read(uses('Bash', { command: 'ls' }), { kind: 'result', text: 'All done.' }).answer).toBe('All done.');
    expect(read(says('Said.'), { kind: 'result', text: 'Something else.' }).answer).toBe('Said.');
  });

  it('ends where the next turn begins, whose tools may have the same names', () => {
    const turn = (command: string, ...rest: AgentEvent[]) => [init, uses('Bash', { command }, 'item_0'), ...rest];
    const { rows, answer } = read(...turn('ls', says('First.'), says('More.')), ...turn('pwd', { kind: 'result', text: 'Second.' }), ...turn('id', says('Third.')));
    expect(rows.map((r) => r.summary ?? r.label)).toEqual(['ls', 'First.\n\nMore.', 'Turn 2', 'pwd', 'Second.', 'Turn 3', 'id']);
    expect(answer).toBe('Third.');
  });
});

describe('the reader', () => {
  it('reads each line once, however they are cut, and passes over what is no event', () => {
    const seen: string[] = [];
    const reader = createEventReader((event) => seen.push(event.kind));
    for (const c of `${lines(init, says('Hi.'))}\nnot JSON\n\n{"kind":\n${lines({ kind: 'result', text: 'Hi.' })}`) reader.push(c);
    reader.finalize();
    expect(seen).toEqual(['system_init', 'assistant', 'result']);
    expect(reader.answer()).toBe('Hi.');
  });
});
