import { describe, it, expect } from 'vitest';
import { createTurnParser } from './claudeOutput';

function ndjson(...frames: unknown[]): string {
  return frames.map(f => JSON.stringify(f)).join('\n');
}

/** A turn that has arrived in one piece. */
function parseTurn(raw: string) {
  const reader = createTurnParser();
  reader.push(raw);
  reader.finalize();
  return { rows: reader.rows(), answer: reader.answer() };
}

describe('the steps', () => {
  it('ignores non-JSON and blank lines', () => {
    expect(parseTurn('not json\n\n   ').rows).toEqual([]);
  });

  it('titles a tool by the file name, not a raw "key: value" dump', () => {
    const raw = ndjson({
      type: 'assistant',
      message: { content: [{ type: 'tool_use', name: 'Write', input: { file_path: 'docs/CONTRIBUTING.md', content: 'x' } }] },
    });
    const rows = parseTurn(raw).rows;
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ kind: 'tool', label: 'Write', summary: 'CONTRIBUTING.md' });
  });

  it('prefers the agent-supplied description as the tool title', () => {
    const raw = ndjson({
      type: 'assistant',
      message: { content: [{ type: 'tool_use', name: 'Bash', input: { command: 'serve .', description: 'Open deck preview' } }] },
    });
    expect(parseTurn(raw).rows[0].summary).toBe('Open deck preview');
  });

  it('previews the command under a described bash step, and the full path for file ops', () => {
    const bash = parseTurn(ndjson({
      type: 'assistant',
      message: { content: [{ type: 'tool_use', name: 'Bash', input: { command: 'find . -name Makefile', description: 'Find build files' } }] },
    })).rows[0];
    expect(bash.summary).toBe('Find build files');
    expect(bash.preview).toBe('find . -name Makefile');

    const read = parseTurn(ndjson({
      type: 'assistant',
      message: { content: [{ type: 'tool_use', name: 'Read', input: { file_path: 'specs/foo/bar.md' } }] },
    })).rows[0];
    expect(read.summary).toBe('bar.md');
    expect(read.preview).toBe('specs/foo/bar.md');

    // A bare command (no description) is already the title — no duplicate preview.
    const bare = parseTurn(ndjson({
      type: 'assistant',
      message: { content: [{ type: 'tool_use', name: 'Bash', input: { command: 'ls' } }] },
    })).rows[0];
    expect(bare.preview).toBeUndefined();
  });

  it('emits thinking but NOT assistant text (text is the answer, not activity)', () => {
    const raw = ndjson({
      type: 'assistant',
      message: { content: [
        { type: 'thinking', thinking: 'let me plan' },
        { type: 'text', text: 'Done — created the file.' },
      ] },
    });
    const rows = parseTurn(raw).rows;
    expect(rows.map(r => [r.kind, r.label])).toEqual([['thinking', 'Thinking']]);
    expect(rows[0].summary).toBe('let me plan');
  });

  it('keeps the full thinking body as expandable detail when long', () => {
    const thinking = 'x'.repeat(400);
    const row = parseTurn(ndjson({ type: 'assistant', message: { content: [{ type: 'thinking', thinking }] } })).rows[0];
    expect(row.detail).toBe(thinking);
  });

  it('skips empty text and empty thinking blocks', () => {
    const raw = ndjson({ type: 'assistant', message: { content: [
      { type: 'text', text: '   ' },
      { type: 'thinking', thinking: '  ' },
    ] } });
    expect(parseTurn(raw).rows).toEqual([]);
  });

  it('surfaces a failed tool result, open by default', () => {
    const raw = ndjson({ type: 'user', message: { content: [{ type: 'tool_result', is_error: true, content: 'boom' }] } });
    expect(parseTurn(raw).rows[0]).toMatchObject({ kind: 'tool_result', label: 'error', defaultOpen: true });
  });

  it('drops a successful tool result (the answer already covers it)', () => {
    const raw = ndjson({ type: 'user', message: { content: [{ type: 'tool_result', content: 'ok' }] } });
    expect(parseTurn(raw).rows).toEqual([]);
  });

  it('drops a successful result frame and surfaces an error one', () => {
    expect(parseTurn(ndjson({ type: 'result', result: 'All done.' })).rows).toEqual([]);
    expect(parseTurn(ndjson({ type: 'result', is_error: true, result: 'failed' })).rows[0])
      .toMatchObject({ label: 'error', defaultOpen: true });
  });
});

describe('the answer', () => {
  it('interleaves narration before a step into the trajectory, trailing text is the answer', () => {
    const raw = ndjson(
      { type: 'assistant', message: { content: [{ type: 'text', text: 'Let me explore the structure.' }] } },
      { type: 'assistant', message: { content: [{ type: 'tool_use', name: 'Bash', input: { command: 'ls' } }] } },
      { type: 'assistant', message: { content: [{ type: 'text', text: "Here's the overview." }] } },
    );
    const { rows, answer } = parseTurn(raw);
    expect(rows.map((r) => [r.kind, r.label])).toEqual([
      ['text', 'note'], // the preamble, in chronological position
      ['tool', 'Bash'],
    ]);
    expect(rows[0].summary).toBe('Let me explore the structure.');
    expect(answer).toBe("Here's the overview."); // the conclusion only
  });

  it('a text-only turn is all answer with no trajectory', () => {
    const { rows, answer } = parseTurn(ndjson({ type: 'assistant', message: { content: [{ type: 'text', text: 'Just a reply.' }] } }));
    expect(rows).toEqual([]);
    expect(answer).toBe('Just a reply.');
  });

  it('ends the answer of a turn where the next turn begins', () => {
    const said = (text: string) => ({ type: 'assistant', message: { content: [{ type: 'text', text }] } });
    const init = { type: 'system', subtype: 'init' };
    const { rows, answer } = parseTurn(ndjson(init, said('First.'), said('More.'), init, said('Second.')));
    expect(rows.map((r) => r.summary ?? r.label)).toEqual(['First.\n\nMore.', 'Turn 2']);
    expect(answer).toBe('Second.');
  });

  it('is what the last line says when the agent says nothing before it', () => {
    const run = { type: 'assistant', message: { content: [{ type: 'tool_use', name: 'Bash', input: { command: 'ls' } }] } };
    expect(parseTurn(ndjson(run, { type: 'result', result: 'All done.' })).answer).toBe('All done.');
    const said = { type: 'assistant', message: { content: [{ type: 'text', text: 'Said.' }] } };
    expect(parseTurn(ndjson(run, said, { type: 'result', result: 'Something else.' })).answer).toBe('Said.');
    expect(parseTurn(ndjson({ type: 'result', is_error: true, result: 'failed' })).answer).toBe('');
  });

  it('that only the last line of a turn gives stays when the next turn begins', () => {
    const init = { type: 'system', subtype: 'init' };
    const { rows, answer } = parseTurn(ndjson(init, { type: 'result', result: 'First.' }, init, { type: 'result', result: 'Second.' }));
    expect(rows.map((r) => r.summary ?? r.label)).toEqual(['First.', 'Turn 2']);
    expect(answer).toBe('Second.');
  });
});

describe('the reader', () => {
  it('names the file of a step in full', () => {
    const { rows } = parseTurn(ndjson({ type: 'assistant', message: { content: [{ type: 'tool_use', name: 'Read', input: { file_path: '/work/app/main.go' } }] } }));
    expect(rows[0]).toMatchObject({ summary: 'main.go', path: '/work/app/main.go' });
  });

  it('reads each line once, however the output is cut, and passes it on', () => {
    const seen: string[] = [];
    const reader = createTurnParser((frame) => seen.push(frame.type!));
    const raw = ndjson({ type: 'system' }, { type: 'assistant', message: { content: [{ type: 'text', text: 'Hi.' }] } }, { type: 'result', total_cost_usd: 1 });
    for (const c of raw) reader.push(c);
    reader.finalize();
    expect(seen).toEqual(['system', 'assistant', 'result']);
    expect(reader.answer()).toBe('Hi.');
  });
});
