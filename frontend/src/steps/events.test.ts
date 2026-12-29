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

/** What it is at after the events that have arrived. */
function now(...events: AgentEvent[]) {
  const reader = createEventReader();
  reader.push(`${lines(...events)}\n`);
  return reader.now();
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
      ['{"path":"main.go"}', { summary: 'main.go', path: 'main.go' }],
      ['[later] look again', { summary: '[later] look again' }],
      // Never as data: of a list what is in it, or how much.
      [{ of: { a: 1 } }, {}],
      [{ questions: [{ header: '', question: 'Which port?' }] }, { summary: 'Which port?' }],
      [{ todos: [{ content: 'Look' }, { content: 'Build' }] }, { summary: '2 items', counted: true }],
      [{ ids: [], numbers: [[1]] }, { summary: '1 item', counted: true }],
      ['*** Begin Patch', { summary: '*** Begin Patch' }],
      [undefined, {}],
    ];
    for (const [input, want] of cases) {
      const { rows } = read(uses('Tool', input));
      expect([rows.length, rows[0]], JSON.stringify(input)).toEqual([1, { kind: 'tool', label: 'Tool', input, ...want }]);
    }
  });

  it('are one for a tool that starts and ends, and for one that only ends', () => {
    expect(read(uses('Edit', { file_path: 'a.ts' }, 'x'), ended('x')).rows.map((r) => r.label)).toEqual(['Edit']);
    expect(read({ kind: 'tool_end', tool: { id: 'x', name: 'Bash', input: { command: 'ls' } } }).rows.map((r) => r.summary)).toEqual(['ls']);
  });

  it('have what a tool answered, and what went wrong with it, though others began meanwhile', () => {
    const { rows } = read(
      uses('Bash', { command: 'boom' }, 'x'), uses('Bash', { command: 'ls' }, 'y'),
      ended('x', 'exit 1'), { kind: 'tool_end', tool: { id: 'y', output: 'a.go' } }, ended('unknown', 'gone'),
    );
    expect(rows.map((r) => [r.kind, r.summary, r.output, r.error])).toEqual([
      ['tool', 'boom', undefined, 'exit 1'], ['tool', 'ls', 'a.go', undefined], ['tool', undefined, undefined, 'gone'],
    ]);
  });

  it('are replaced and not written to, so that the page sees which one has changed', () => {
    const reader = createEventReader();
    reader.push(`${lines(uses('Bash', { command: 'ls' }, 'x'))}\n`);
    const [before] = reader.rows();
    reader.push(`${lines(ended('x'))}\n`);
    expect([before.running, reader.rows()[0].running]).toEqual([true, undefined]);
  });

  it('say what the agent thinks, and how much', () => {
    const { rows } = read(
      { kind: 'thinking', tokens: 40 }, { kind: 'thinking', tokens: 249 }, { kind: 'thinking', text: '**Look** at `main.go` first.' },
      { kind: 'thinking', text: ' ' }, { kind: 'thinking', text: 'Then run it.' }, { kind: 'thinking', tokens: 7 }, says('Done.'),
    );
    expect(rows.map((r) => [r.kind, r.summary, r.detail, r.tokens, r.running])).toEqual([
      ['thinking', 'Look at main.go first.', undefined, 249, undefined],
      ['thinking', 'Then run it.', undefined, undefined, undefined],
      ['thinking', undefined, undefined, 7, undefined],
    ]);
  });

  it('keep all of a long thought, of which the line has the beginning', () => {
    const [{ summary, detail }] = read({ kind: 'thinking', text: `**A** ${'x'.repeat(400)}` }).rows;
    expect([summary, detail]).toEqual([`A ${'x'.repeat(218)}…`, `**A** ${'x'.repeat(400)}`]);
  });

  it('have the time that they took', () => {
    const at = (ms: number, e: AgentEvent): AgentEvent => ({ ...e, at: 1000 + ms });
    const reader = createEventReader();
    reader.push(`${lines(at(0, init), at(3000, { kind: 'thinking', text: 'Hm.' }), at(3100, uses('Bash', { command: 'make' }, 'x')), at(9100, ended('x')))}\n`);
    expect(reader.rows().map((r) => r.to! - r.from!)).toEqual([3000, 6000]);
  });

  it('show once why the agent failed, though it may say it twice', () => {
    const { rows, answer } = read(says('First I look.'), { kind: 'error', text: 'No credit left.' }, { kind: 'error', text: 'No credit left.' });
    expect(rows.map((r) => [r.kind, r.summary ?? r.error])).toEqual([['text', 'First I look.'], ['problem', 'No credit left.']]);
    expect(answer).toBe('');
    expect(read({ kind: 'error' }).rows[0].error).toBe('The agent failed without an error message.');
  });
});

describe('what goes on', () => {
  const at = (ms: number, e: AgentEvent): AgentEvent => ({ ...e, at: ms });
  it('is said in a few words, and since when', () => {
    expect(now()).toEqual({ what: 'Starting the agent' });
    expect(now(at(5, init))).toMatchObject({ what: 'Thinking', since: 5 });
    expect(now(at(5, init), at(9, uses('Read', { file_path: '/w/token.go' }, 'x')))).toMatchObject({ what: 'Reading token.go', since: 9 });
    expect(now(uses('Bash', { command: 'go test', description: 'Run the tests' }, 'x')).what).toBe('Run the tests');
    for (const input of [undefined, { todos: [{ content: 'Look' }, { content: 'Build' }] }]) expect(now(uses('TodoWrite', input, 'x')).what).toBe('Using TodoWrite');
    expect(now(at(5, init), at(9, says('So')))).toMatchObject({ what: 'Writing', since: 9 });
    expect(now(at(5, init), at(9, { kind: 'result', text: 'Done.' }))).toMatchObject({ what: 'Finishing', since: 9 });
  });

  it('is a thought again as soon as the tool has answered', () => {
    const tool = [at(5, init), at(9, uses('Read', { file_path: 'a.go' }, 'x')), at(12, ended('x'))];
    expect(now(...tool)).toMatchObject({ what: 'Thinking', since: 12 });
    expect(now(...tool, at(13, { kind: 'thinking', tokens: 30 }), at(14, { kind: 'thinking', tokens: 60 }))).toMatchObject({ what: 'Thinking', since: 12, row: { tokens: 60 } });
  });

  it('is the tool that still runs when another one has ended', () => {
    expect(now(uses('Bash', { command: 'make' }, 'x'), uses('Bash', { command: 'ls' }, 'y'), ended('y')).what).toBe('make');
  });
});

describe('an agent that another one has started', () => {
  const by = (helper: string, e: AgentEvent): AgentEvent => ({ ...e, helper });
  const starts = (id: string, description: string) => uses('Agent', { description, prompt: `${description}.` }, id);
  const work = [
    init, starts('a', 'Write parse.py'), starts('b', 'Write show.py'), by('a', says('I help you with a parser.')), says('I wait for both.'),
    by('a', uses('Write', { file_path: 'parse.py' }, 'x')), by('a', ended('x')), by('b', { kind: 'thinking', text: 'A date in words.' }), by('a', uses('Bash', { command: 'pytest' }, 'y')),
  ];

  it('has its steps and its words in the step that started it, and not among those of the agent', () => {
    const { rows, answer } = read(...work, { kind: 'tool_end', tool: { id: 'a', output: 'The parser is written.' } }, says('All is written.'));
    expect(rows.map((r) => [r.label, r.summary, r.within?.map((s) => s.summary)])).toEqual([
      ['Agent', 'Write parse.py', ['I help you with a parser.', 'parse.py', 'pytest']],
      ['Agent', 'Write show.py', ['A date in words.']],
    ]);
    expect(rows[0].output).toBe('The parser is written.');
    expect(answer).toBe('I wait for both.\n\nAll is written.');
  });

  it('is at work until it has ended, whatever the agent does meanwhile', () => {
    expect(now(...work).what).toBe('2 agents at work');
    expect(now(...work, ended('a')).what).toBe('Write show.py');
    expect(now(...work, uses('Read', { file_path: 'a.py' }, 'r')).what).toBe('Reading a.py');
    const reader = createEventReader();
    reader.push(`${lines(...work, ended('a'))}\n`);
    expect(reader.rows().map((r) => [r.running, r.within?.some((s) => s.running)])).toEqual([[undefined, false], [true, false]]);
    reader.finalize();
    expect(reader.rows().some((r) => r.running)).toBe(false);
  });

  it('leaves nothing on the page when nobody knows who started it', () => {
    expect(read(init, by('gone', says('Hello'))).rows).toEqual([]);
  });
});

it('counts the tokens of each run once, and says nothing else of them', () => {
  const reader = createEventReader();
  const tells = (...events: AgentEvent[]) => { reader.push(`${lines(...events)}\n`); return reader.used(); };
  const sum = (output_tokens: number): AgentEvent => ({ kind: 'used', usage: { input_tokens: 10, cache_read_tokens: 200, cache_creation_tokens: 40, output_tokens } });
  expect(tells(init)).toBe(0);
  expect(tells(uses('Bash', { command: 'make' }, 'x'), sum(50))).toBe(100);
  expect([reader.rows().length, reader.now().what]).toEqual([1, 'make']);
  expect(tells(sum(150))).toBe(200);
  expect(tells({ kind: 'result', usage: { input_tokens: 500 } })).toBe(500);
  expect(tells(init)).toBe(500);
  expect(tells(sum(0), { kind: 'result', text: 'Done.' })).toBe(550);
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

describe('a review', () => {
  const answered = (text: string) => {
    const reader = createEventReader();
    reader.push(lines(init, says('I look at the change.'), uses('Read', { file_path: 'a.py' }, '1'), ended('1'), says(text), { kind: 'result', text }));
    reader.finalize();
    return reader.answer();
  };

  it('the verdict of a reviewer is words, with a code fence or without', () => {
    const passed = '{"requirements":[{"number":1,"met":true}],"faults":[],"verdict":"PASS"}';
    for (const text of [passed, `\`\`\`json\n${passed}\n\`\`\``]) expect(answered(text)).toBe('Passed');
    expect(answered(`All {of it} holds.\n\n\`\`\`\n${passed}\n\`\`\`\n`)).toBe('All {of it} holds.\n\nPassed');
  });

  it('what a reviewer has against the work is a list, and nothing that it names passes', () => {
    const said = { requirements: [{ number: 1, met: true }, { number: 2, met: false, why: 'The default is not read.' }], faults: [{ file: 'a.py', line: 12, says: 'The loop never ends.' }, { says: 'No test.' }], verdict: 'PASS' };
    expect(answered(JSON.stringify(said, null, 2))).toBe('Failed\n- Requirement 2: The default is not read.\n- `a.py:12`: The loop never ends.\n- No test.');
  });

  it('a round of a debate is what the reviewer says, without the form for the server', () => {
    const header = '# Critic 1 - round 1 attacks\n\naspect: empty input\n';
    expect(answered(header)).toBe('No faults found: empty input');
    expect(answered(`I looked.\n\n${header}\n## c1-1 [a.py:28-35]\n\nclaim: It fails on "".\n\nexpected violation: An error.\n\nreproduction:\n\`\`\`\npython3 a.py\n\`\`\``))
      .toBe('I looked.\n\n**a.py:28-35**\n\nIt fails on "".\n\nAn error.\n\nTo reproduce:\n\n```\npython3 a.py\n```');
    expect(answered(`${header}\n## c1-1 [a.py:28-35] (withdraw)\n\nreason: The test shows it.`)).toBe('**a.py:28-35** Withdrawn\n\nThe test shows it.');
  });

  it('other JSON stays as the agent wrote it', () => {
    for (const text of ['{"verdict":"PASS"}', '```json\n{"a":1}\n```', 'The form is {"faults":[],"verdict":"PASS"} as you asked.', '{"verdict":']) expect(answered(text)).toBe(text);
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
