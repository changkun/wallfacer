import { describe, expect, it } from 'vitest';
import type { AgentEvent } from '../api/types';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { openWorkspace, press, settle, show, stores, textsIn } from '../../tests/page';
import { createEventReader, type ActivityRow } from './events';
import { linesOf } from './lines';
import StepList from './StepList.vue';
import { stepsInShort } from './words';

const FOLDERS = ['/work/app'];
const draw = (rows: ActivityRow[], props: Record<string, unknown> = {}) =>
  show(StepList, { pinia: stores(), props: { lines: linesOf(rows), folders: FOLDERS, ...props } });

/** One use of a tool, with what came of it. */
function used(name: string, input: unknown, end: { output?: string; error?: string } = {}): ActivityRow[] {
  const reader = createEventReader();
  const events: AgentEvent[] = [{ kind: 'tool_start', tool: { id: 'x', name, input } }, { kind: 'tool_end', tool: { id: 'x', ...end } }];
  reader.push(events.map((e) => `${JSON.stringify(e)}\n`).join(''));
  return reader.rows();
}

/** Opens the one step, and reads what is in it. */
async function opened(...of: Parameters<typeof used>) {
  const { host } = await draw(used(...of));
  host.querySelector('details')!.open = true;
  await settle();
  return host.querySelector<HTMLElement>('.detail')!;
}

describe('the steps of an agent', () => {
  it('name a file once, from the folder of the workspace on, and open it', async () => {
    const files: unknown[] = [];
    const path = '/work/app/internal/auth/token.go';
    const { host } = await draw(used('Read', { file_path: path }, { output: 'package auth' }), { opens: true, onOpen: (f: unknown) => files.push(f) });
    expect(textsIn(host.querySelector('summary')!)).toBe('Read internal/auth/token.go');
    await press('internal/auth/token.go');
    expect(files).toEqual([{ folder: '/work/app', path, label: 'internal/auth/token.go' }]);
    expect(host.querySelector('details')!.open).toBe(false);
  });

  it('name a spec that is in the app as links do, and open it', async () => {
    const pinia = stores();
    openWorkspace('one', FOLDERS);
    useOpenWorkspaceStore().state!.workspace.specs_at[FOLDERS[0]] = { folder: '', dir: '/kept/specs/app-1/specs', kept: 1 };
    const files: { path: string }[] = [];
    const path = '/kept/specs/app-1/specs/local/a.md';
    const { host } = await show(StepList, { pinia, props: { lines: linesOf(used('Write', { file_path: path })), folders: FOLDERS, onOpen: (f: { path: string }) => files.push(f) } });
    expect(textsIn(host.querySelector('summary, .step__line')!)).toBe('Write specs/local/a.md');
    await press('specs/local/a.md');
    expect(files.map((f) => f.path)).toEqual([path]);
  });

  it('only name a file where there is nothing to open it with', async () => {
    const { host } = await draw(used('Read', { file_path: '/work/app/cmd/a.go' }));
    expect(host.textContent).toContain('cmd/a.go');
    expect(host.querySelector('button')).toBeNull();
    await draw([{ kind: 'text', label: 'note', summary: 'It is in `cmd/a.go:12`.' }]);
    expect(textsIn(document.body)).toContain('cmd/a.go:12');
    expect(document.querySelector('a')).toBeNull();
  });

  it('show a file outside the workspace by its name', async () => {
    const { host } = await draw(used('Read', { file_path: '/etc/hosts' }));
    expect(host.textContent).toContain('hosts');
    expect(host.querySelector('button')).toBeNull();
    expect(host.querySelector('[title="/etc/hosts"]')).not.toBeNull();
  });

  it('say how much a tool was given where it has no words for it, and show no data', async () => {
    const todos = [{ content: 'Look', status: 'completed' }, { content: 'Build', status: 'in_progress' }];
    const line = async (name: string, input: unknown) => textsIn((await draw(used(name, input))).host.querySelector('.step__line')!);
    expect(await line('TodoWrite', { todos })).toBe('TodoWrite 2 items');
    expect(await line('ask', { questions: [{ question: 'Which port?', options: [{ label: '80' }] }] })).toBe('ask Which port?');
    expect(await line('set', { of: { a: 1 } })).toBe('set');
  });

  it('say at once that one failed, and show the command beside what it is for', async () => {
    const { host } = await draw(used('Bash', { description: 'Run the tests', command: 'go test ./...' }, { error: 'exit 1: no such package' }));
    expect(host.querySelector('code')!.textContent).toBe('go test ./...');
    // A narrow window cuts it off.
    expect(host.querySelector('code')!.title).toBe('go test ./...');
    expect(textsIn(host.querySelector('summary')!)).toBe('Bash Run the tests go test ./... Failed');
  });

  it('show why the agent failed without a press', async () => {
    const { host } = await draw([{ kind: 'problem', label: 'Problem', error: 'No credit left.' }]);
    expect(textsIn(host)).toBe('No credit left.');
  });
});

describe('a step that is opened', () => {
  it('shows the command, which can be copied, and what it printed', async () => {
    const detail = await opened('Bash', { command: 'cd /work\ngo test ./...', description: 'Test', timeout: 60000 }, { output: 'ok  	app	0.2s' });
    expect(detail.querySelector('pre')!.textContent).toBe('cd /work\ngo test ./...');
    expect(detail.querySelector('[aria-label="Copy command"]')).not.toBeNull();
    expect(textsIn(detail)).toContain('Timeout 60000');
    expect([...detail.querySelectorAll('pre')].at(-1)!.textContent).toBe('ok  	app	0.2s');
    // What the line of the step says is not said again, and nothing is shown as data.
    expect(detail.textContent).not.toMatch(/Test|[{}"]/);
  });

  it('shows what became of the text, with the lines around it', async () => {
    const detail = await opened('Edit', { file_path: 'a.go', old_string: 'func a() {\n\treturn 1\n}', new_string: 'func a() {\n\treturn 2\n}', replace_all: false }, { output: 'The file a.go has been updated.' });
    expect([...detail.querySelectorAll('.detail__line')].map((l) => l.textContent)).toEqual([' func a() {', '-\treturn 1', '+\treturn 2', ' }']);
    expect(textsIn(detail)).toContain('Replace all false');
    expect(textsIn(detail)).not.toContain('has been updated');
  });

  it('shows each of several changes', async () => {
    const detail = await opened('MultiEdit', { file_path: 'a.go', edits: [{ old_string: 'a', new_string: 'b' }, { old_string: '', new_string: 'c' }] });
    expect([...detail.querySelectorAll('.detail__line')].map((l) => l.textContent)).toEqual(['-a', '+b', '+c']);
  });

  it('shows the list of what is to do', async () => {
    const detail = await opened('TodoWrite', { todos: [{ content: 'Look', status: 'completed' }, { content: 'Build', status: 'in_progress' }, { content: 'Test', status: 'pending' }] });
    expect([...detail.querySelectorAll('li')].map((l) => [l.className, l.textContent])).toEqual([['is-done', 'Look'], ['is-now', 'Build'], ['is-open', 'Test']]);
  });

  it('shows the values of any other tool by their names', async () => {
    const detail = await opened('ask', { questions: [{ header: 'Port', multiSelect: false }], max_results: 3, tags: ['a', 'b'], none: null }, { output: '{"answer":{"port":80}}' });
    expect([...detail.querySelectorAll('dt')].map((t) => [t.textContent, t.nextElementSibling!.textContent])).toEqual([
      ['Questions 1 › Header', 'Port'], ['Questions 1 › Multi select', 'false'], ['Max results', '3'], ['Tags', 'a, b'], ['Answer › Port', '80'],
    ]);
  });

  it('has nothing to open when its line says all of it', async () => {
    const { host } = await draw(used('search', { words: 'token' }));
    expect(textsIn(host)).toBe('search token');
    expect(host.querySelector('details')).toBeNull();
  });
});

describe('many steps in a row', () => {
  const step = (label: string, more: Partial<ActivityRow> = {}): ActivityRow => ({ kind: 'tool', label, summary: `${label} it`, ...more });
  const text = (summary: string): ActivityRow => ({ kind: 'text', label: 'note', summary });
  const folded = (host: Element) => [...host.querySelectorAll('.steps > li')].map((l) => textsIn(l));

  it('are one line between two things that the agent says', async () => {
    const { host } = await draw([
      text('I look first.'), step('Bash', { from: 1000, to: 2000 }), step('Bash', { error: 'exit 1' }), { kind: 'thinking', label: 'Thinking', tokens: 249 }, step('Read', { from: 60_000, to: 65_000 }),
      text('It is in one file.'), step('Edit'),
    ]);
    expect(folded(host)).toEqual(['I look first.', '4 steps Bash ×2, Read 1 failed 249 tokens 1m 4s', 'It is in one file.', 'Edit Edit it']);
  });

  it('are drawn when somebody opens them', async () => {
    const { host } = await draw([step('Bash'), step('Read'), step('Edit')]);
    expect(host.querySelectorAll('.step')).toHaveLength(0);
    host.querySelector('details')!.open = true;
    await settle();
    expect([...host.querySelectorAll('.step')].map((s) => textsIn(s))).toEqual(['Bash Bash it', 'Read Read it', 'Edit Edit it']);
  });

  it('have no second fold in a list that was unfolded for them, unless it keeps apart several runs', () => {
    const many = [step('Read'), step('Read'), step('Edit')];
    const inFold = (rows: ActivityRow[]) => linesOf(rows, { fold: 'several' }).map((l) => [l.at, l.rows.length]);
    expect(inFold([text('I look first.'), ...many, text('Done.')])).toEqual([[0, 1], [1, 1], [2, 1], [3, 1], [4, 1]]);
    expect(inFold([...many, text('And now?'), ...many])).toEqual([[0, 3], [3, 1], [4, 3]]);
  });

  it('of another agent stand in a line of their own, which says what it does and opens to all of them', async () => {
    const helper = step('Agent', { summary: 'Write parse.py', output: '**58 tests** pass.', within: [step('Read'), step('Write'), text('It is written.'), step('Bash', { summary: 'Run the tests', preview: 'go test', running: true })] });
    const { host } = await draw([step('Read'), step('Read'), step('Read'), { ...helper, running: true }]);
    const line = host.querySelectorAll('summary')[1];
    expect(textsIn(line)).toBe('Agent Write parse.py Run the tests 4 steps');

    const done = await draw([helper]);
    expect(textsIn(done.host)).toBe('Agent Write parse.py 4 steps');
    done.host.querySelector('details')!.open = true;
    await settle();
    expect(textsIn(done.host)).toContain('58 tests pass. Read Read it Write Write it It is written.');
  });

  it('leave out the one that goes on, which the last line shows', () => {
    const goes = step('Bash', { running: true });
    expect(linesOf([step('Read'), step('Read'), step('Read'), goes], { now: goes }).map((l) => l.rows.length)).toEqual([3]);
  });
});

describe('the tools of many steps', () => {
  const step = (label: string): ActivityRow => ({ kind: 'tool', label });
  it('are told in short', () => {
    const steps: ActivityRow[] = [...['Read', 'Read', 'Edit'].map(step), { kind: 'thinking', label: 'Thinking' }, { kind: 'text', label: 'note', summary: 'x' }, ...['Bash', 'Grep', 'Glob', 'LS', 'Task', 'WebFetch'].map(step)];
    expect(stepsInShort(steps)).toBe('9 steps: Read ×2, Edit, Bash, Grep, Glob, LS, …');
    expect(stepsInShort(steps.slice(0, 1))).toBe('1 step: Read');
  });
});
