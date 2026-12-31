import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { nextTick } from 'vue';
import { aChat, attach, message, said, serveChats, specTree, used } from '../../tests/chat';
import { ChatsPage, openName } from '../../tests/chatsPage';
import { fieldAtFoot, withFoot } from '../../tests/foot';
import { aFile, drop, keeping, listed } from '../../tests/files';
import { modelsOf, settingsWith } from '../../tests/models';
import { alerts, control, field, fill, key, openWorkspace, press, Refusal, settle, show, stores, textIn, windowIs, wordsOf, type Said } from '../../tests/page';
import { aSpec } from '../../tests/specs';
import { useConfigStore } from '../stores/config';
import { useSpecStore } from '../stores/specs';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import { useChatStore } from './chats';
import { useChatPrefs } from './prefs';

const box = () => field('Message');
const log = () => document.querySelector('[role="log"]')!.textContent!.replace(/\s+/g, ' ');
const wait = (ms: number) => new Promise((r) => { setTimeout(r, ms); });

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});
/** What goes with the next message. */
const attached = () => [...document.querySelectorAll('[aria-label="Attached"]')].map(wordsOf);
const isAsked = (question: string) => document.body.textContent!.includes(question);
const page = (at = '/projects/first') => show(ChatsPage, { pinia, at });
async function write(text: string) {
  await fill(box(), text);
}
/** A key while an input method composes a word. */
async function compose(name: string, how: KeyboardEventInit) {
  box().dispatchEvent(new Event('compositionstart', { bubbles: true }));
  await key(box(), name, how);
  box().dispatchEvent(new Event('compositionend', { bubbles: true }));
  await wait(60); // the editor waits this long for what the input method has written
}

describe('writing a message', () => {
  it('sends with Enter, and not while a word is composed', async () => {
    const server = serveChats([aChat('a')]);
    await page();
    await write('nihao');
    await compose('Enter', { isComposing: true });
    await compose('Enter', { keyCode: 229 });
    await key(box(), 'Enter', { shiftKey: true });
    expect(server.posted()).toEqual([]);
    await key(box(), 'Enter');
    expect(server.posted()).toEqual([{ thread: 'a', message: 'nihao' }]);
    expect(textIn(box())).toBe('');
  });

  it('begins a line with Enter while there is nothing to send, and sends nothing with the other key either', async () => {
    const server = serveChats([aChat('a')]);
    await page();
    await key(box(), 'Enter');
    await key(box(), 'Enter');
    expect(textIn(box())).toBe('\n\n');
    await key(box(), 'Enter', { metaKey: true });
    expect(textIn(box())).toBe('\n\n');
    expect(server.posted()).toEqual([]);
    await write('Hello');
    await key(box(), 'Enter');
    expect(server.posted()).toEqual([{ thread: 'a', message: 'Hello' }]);
  });

  it('can leave Enter to new lines', async () => {
    const server = serveChats([aChat('a')]);
    await page();
    await write('Hello');
    useChatPrefs().sendWith = 'cmd-enter';
    await key(box(), 'Enter');
    expect(server.posted()).toEqual([]);
    await key(box(), 'Enter', { metaKey: true });
    expect(server.posted()).toHaveLength(1);
  });

  it('gives the text the whole width of a narrow window, with the model on the line below it', async () => {
    const width = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(300);
    onTestFinished(() => width.mockRestore());
    serveChats([aChat('a')]);
    await page();
    const inField = [...box().closest('.md-field')!.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') ?? b.title);
    expect(inField).toEqual(['Insert', 'Formatting', 'Mention', 'Model: Auto (Claude)', 'Send']);
  });

  it('sends the chosen model, also with the next message, until its account cannot be used', async () => {
    const server = serveChats([aChat('a')]);
    await page();
    expect(control(/^Model:/).title).toBe('Model: Auto (Claude)');
    await press(/^Model:/);
    await press('Older');
    await press('Opus 4.6');
    expect(control(/^Model:/).title).toBe('Model: Opus 4.6');
    for (const text of ['Hello', 'And more']) {
      await write(text);
      await key(box(), 'Enter');
    }
    expect(server.posted()).toMatchObject([{ model: 'claude-opus-4-6' }, { model: 'claude-opus-4-6' }]);
    const config = useConfigStore();
    config.server = settingsWith({ model: 'grok', models: config.server!.models!.map((m) => ({ ...m, ready: m.account !== 'claude' })) });
    await settle();
    expect(control(/^Model:/).title).toContain('Grok Build');
  });

  it('has the model in the field, at the left of what sends or stops', async () => {
    const server = serveChats([aChat('a')]);
    await page();
    const buttons = () => [...box().closest('.prompt-box')!.querySelectorAll('button')].map((b) => b.getAttribute('aria-label')).slice(-2);
    expect(buttons()).toEqual(['Model: Auto (Claude)', 'Send']);
    await write('Hello');
    await key(box(), 'Enter');
    expect(buttons()).toEqual(['Model: Auto (Claude)', 'Stop']);
    await server.finish('');
  });

  it('sends a program that was chosen without a model', async () => {
    const server = serveChats([aChat('a')]);
    await page();
    await press(/^Model:/);
    await press('OpenCode');
    await press('Default model');
    await write('Hello');
    await key(box(), 'Enter');
    expect(server.posted()).toMatchObject([{ model: 'opencode:' }]);
  });

  it('keeps the text of each chat', async () => {
    serveChats([aChat('a', 'Rail'), aChat('b', 'Docs')]);
    await page();
    await write('for Rail');
    await press(/^Docs/);
    expect(textIn(box())).toBe('');
    await press(/^Rail/);
    expect(textIn(box())).toBe('for Rail');
  });

  it('can be a file alone, which names the chat and stays with its message', async () => {
    const server = serveChats([], keeping());
    await page();
    await drop(box(), { files: [aFile('wanted.png', 'x', 'image/png')] });
    await press('Send');
    expect(server.posted()).toMatchObject([{ message: '', files: ['f1'] }]);
    expect(listed('Files to attach')).toEqual([]);
    const [there] = document.querySelectorAll('[aria-label="Attachments"] a');
    expect(there.getAttribute('href')).toBe(`/api/o/local/w/one/agent/sessions/${server.posted()[0].thread}/files/f1.txt`);
    expect(openName()).toBe('wanted.png');
    // The next one waits, and comes back into the field with its file.
    await write('and this');
    await drop(box(), { files: [aFile('more.txt')] });
    await press('Send');
    expect([...document.querySelectorAll('.queue [aria-label="Attachments"] a')].map((a) => a.textContent)).toEqual([expect.stringContaining('f2.txt')]);
    await press('Edit message');
    expect(listed('Files to attach')).toEqual(['f2.txt']);
    expect(textIn(box())).toBe('and this');
  });

  it('gives a file back when it was refused', async () => {
    serveChats([aChat('a')], { ...keeping(), 'POST /agent/messages': new Refusal(422, 'A file is not there any more.') });
    await page();
    await drop(box(), { files: [aFile('a.txt')] });
    await press('Send');
    expect(alerts().join()).toContain('A file is not there any more.');
    expect(listed('Files to attach')).toEqual(['a.txt']);
  });

  it('gives the text back with the reason when it was refused', async () => {
    serveChats([aChat('a')], { 'POST /agent/messages': new Refusal(409, 'The task has started.', 'chat_task_started') });
    await page();
    await write('Hello');
    await press('Send');
    expect(textIn(box())).toBe('Hello');
    expect(alerts()).toEqual(['The message was not sent. The task has started.']);
  });

  it('offers commands at the beginning only, and files anywhere', async () => {
    serveChats([aChat('a')]);
    await page();
    await write('please look at /');
    expect(document.querySelector('[role="listbox"][aria-label="Suggestions"]')).toBeNull();
    await write('/');
    await key(box(), 'ArrowDown');
    await compose('Enter', { isComposing: true });
    expect(textIn(box())).not.toContain('explain');
    await write('/');
    await key(box(), 'ArrowDown');
    await key(box(), 'Enter');
    expect(textIn(box())).toBe('/explain ');
    await write('see @tok');
    await key(box(), 'Tab');
    expect(textIn(box())).toBe('see @app/token.go ');
  });

  it('names an artifact, so that every agent finds it', async () => {
    serveChats([aChat('a')], { 'GET /pages': { pages: [
      { folder: '/kept/one/pages', path: 'Release plan.html', part: false, url: '', size: 1, modified: '' },
    ] } });
    await page();
    await write('make @pla');
    expect([...document.querySelectorAll('[role="option"]')].map(wordsOf)).toEqual(['Release plan Artifacts/Release plan.html']);
    await key(box(), 'Tab');
    expect(textIn(box())).toBe('make `Release plan.html` ');
  });

  it('offers the same from its buttons, for who does not know the signs', async () => {
    serveChats([aChat('a')]);
    await page();
    await write('look at');
    await press('Mention');
    await key(box(), 'Tab');
    expect(textIn(box())).toBe('look at @app/rail.go ');
    await write('the rail');
    await press('Insert');
    await press('Command');
    await key(box(), 'ArrowDown');
    await key(box(), 'Enter');
    expect(textIn(box())).toMatch(/^\/[\w-]+ the rail$/);
  });

  it('is for a new spec after a press, with a label in place of the command', async () => {
    const server = serveChats([], { 'GET /specs/tree': specTree(aSpec('specs/x.md', { title: 'Token rotation' })) });
    useSpecStore().focusedSpecPath = 'specs/x.md';
    await page('/plan');
    await press('New spec');
    // Not the spec that is open, and neither the other ways to begin nor the commands are there.
    expect(attached()).toEqual(['New spec']);
    expect(textIn(box())).toBe('');
    expect([isAsked('What should be built?'), isAsked('What should we work on?')]).toEqual([true, false]);
    expect(document.activeElement).toBe(box());
    for (const name of ['Explain project', 'Command']) expect(() => control(name)).toThrow();
    await drop(box(), { files: [aFile('a.txt')] });
    await key(box(), 'Enter', { metaKey: true });
    expect(server.posted()).toEqual([]);
    expect((control('Send') as HTMLButtonElement).disabled).toBe(true);

    await press('Remove New spec');
    expect([isAsked('What should be built?'), isAsked('What should we work on?')]).toEqual([false, true]);
    expect(attached()).toEqual(['Spec: Token rotation']);
    await write('/create ');
    expect(attached()).toEqual(['New spec']);
    await write('Limits for each person');
    await press('Send');
    expect(server.posted()).toMatchObject([{ message: '/create Limits for each person' }]);
    expect(server.posted()[0].focused_spec).toBeUndefined();
    expect(log()).toContain('New spec: Limits for each person');
    expect(document.querySelector('nav')!.textContent).toContain('New spec: Limits for each person');
  });

  it('makes the chat one about the new spec, which it does not name twice', async () => {
    serveChats([aChat('a')], {
      'GET /specs/tree': specTree(aSpec('specs/limits.md', { title: 'Limits' })),
      'GET /agent/messages': [message('user', '/create Limits', { focused_spec: 'specs/limits.md' })],
    });
    await page();
    await write('/create Limits');
    await press('Send');
    expect(useChatStore().kept('a').spec).toBe('specs/limits.md');
    expect(log()).toContain('New spec: Limits');
    expect(log()).not.toContain('Context');
    expect(attached()).toEqual(['Spec: Limits']);
  });

  it('has its label again when it was refused', async () => {
    serveChats([aChat('a')], { 'POST /agent/messages': new Refusal(500, 'The disk is full.') });
    await page();
    await write('/create Limits');
    await press('Send');
    expect(textIn(box())).toBe('Limits');
    expect(control('Remove New spec')).toBeTruthy();
  });

  it('is sent by any other way with one press, and by none while somebody writes', async () => {
    const server = serveChats([]);
    await page();
    await write('and one more');
    expect(() => control('Explain project')).toThrow();
    await write('');
    await press('Explain project');
    expect(server.posted()).toMatchObject([{ message: '/explain' }]);
    // The command is called what the button said, in the chat and in the list.
    expect(log()).toContain('Explain project');
    expect(log()).not.toContain('/explain');
    expect(document.querySelector('nav')!.textContent).toContain('Explain project');
  });

  it('is begun in the ways that fit the spec that it is about', async () => {
    const asked: string[] = [];
    serveChats([], {
      'GET /specs/tree': specTree(aSpec('specs/x.md', { title: 'Token rotation' })),
      'GET /agent/starts': (_: unknown, url: URL) => {
        asked.push(url.searchParams.get('spec') ?? '');
        return [{ command: { name: 'review', label: 'Review changes', needs_text: false }, files: 3 }];
      },
    });
    await page();
    expect(control(/^Review changes/).textContent).toContain('3 files');
    await attach('Token rotation');
    expect(asked).toEqual(['', 'specs/x.md']);
  });

  it('needs a model that is ready', async () => {
    useConfigStore().server = settingsWith({ models: modelsOf() });
    serveChats([]);
    await page();
    expect(control('Connect').getAttribute('href')).toBe('/settings?tab=models');
    expect(() => control('Explain project')).toThrow();
  });

  it('sends a command that is written in full with one Enter', async () => {
    const server = serveChats([aChat('a')], { 'GET /specs/tree': specTree(aSpec('specs/x.md', { title: 'X' })) });
    server.state.messages.a = [message('user', 'Hello', { focused_spec: 'specs/x.md' })];
    await page();
    await write('/break-down');
    await key(box(), 'Enter');
    expect(server.posted()).toMatchObject([{ message: '/break-down', focused_spec: 'specs/x.md' }]);
  });

  it('offers the commands that fit what the chat is about', async () => {
    const server = serveChats([aChat('a'), aChat('t', 'Task: Export', { mode: 'task', task_id: 't1' })], { 'GET /specs/tree': specTree(aSpec('specs/x.md', { title: 'X' })) });
    const offered = async () => {
      await write('/');
      const names = [...document.querySelectorAll('[role="option"] b')].map((b) => b.textContent);
      await write('');
      return names;
    };
    await page();
    expect(await offered()).toEqual(['/create', '/explain']);
    // Which ones fit the state of a spec is for the server to say.
    server.answers({ 'GET /agent/commands': [{ name: 'summarize', label: 'Summarize', description: '', usage: '/summarize', on_spec: true, needs_text: false }] });
    await attach('X');
    expect(await offered()).toEqual(['/summarize']);
    expect(server.calls.filter((c) => c.call === 'GET /agent/commands').at(-1)!.query).toEqual({ spec: 'specs/x.md' });
    await press(/^Task: Export/);
    expect(await offered()).toEqual(['/explain']);
  });

  it('says why no commands are offered', async () => {
    serveChats([aChat('a')], { 'GET /agent/commands': new Refusal(500, 'The disk is full.') });
    await page();
    await write('/');
    expect(alerts()).toEqual(['The commands could not be loaded. The disk is full.']);
  });
});

describe('what a message is about', () => {
  const tree = specTree(aSpec('specs/x.md', { title: 'Token rotation' }), aSpec('specs/y.md', { title: 'Rails' }));

  it('is not the spec that was open on another page', async () => {
    const server = serveChats([aChat('a')], { 'GET /specs/tree': tree });
    useSpecStore().focusedSpecPath = 'specs/x.md';
    await page();
    await write('Hello');
    await press('Send');
    expect(server.posted()[0].focused_spec).toBeUndefined();
  });

  it('is chosen and shown, also for a command that was refused without one', async () => {
    const refused = new Refusal(422, 'This command works on a spec.', 'chat_command_on_spec');
    let answer: Said<'POST /agent/messages'> = refused;
    const server = serveChats([aChat('a')], { 'GET /specs/tree': tree, 'POST /agent/messages': () => answer });
    await page();
    await write('/break-down');
    await press('Send');
    expect(alerts()[0]).toContain('This command works on a spec.');
    expect(textIn(box())).toBe('/break-down');
    answer = { status: 'accepted' };
    server.state.messages.a = [message('user', '/break-down', { focused_spec: 'specs/x.md' })];
    await attach('Token rotation');
    await press('Send');
    expect(server.posted()[1]).toMatchObject({ message: '/break-down', focused_spec: 'specs/x.md' });
    // It stands under the field already.
    expect(log()).not.toContain('Context');
    expect(attached()).toEqual(['Spec: Token rotation']);
    expect(control('Spec: Token rotation').getAttribute('href')).toBe('/plan?spec=specs/x.md');
  });

  it('is said at the message once the chat is about something else', async () => {
    const server = serveChats([aChat('a')], { 'GET /specs/tree': tree });
    server.state.messages.a = [message('user', 'Break it down', { focused_spec: 'specs/x.md' }), message('assistant', 'Done.')];
    await page();
    expect([attached(), log().includes('Context')]).toEqual([['Spec: Token rotation'], false]);
    await attach('Rails');
    expect(attached()).toEqual(['Spec: Rails']);
    expect(log()).toContain('Context: Token rotation');
    expect(control('Token rotation').getAttribute('href')).toBe('/plan?spec=specs/x.md');
  });
});

describe('the specs to choose from', () => {
  it('are found by their names', async () => {
    serveChats([aChat('a')], { 'GET /specs/tree': specTree(aSpec('specs/x.md', { title: 'Token rotation' }), aSpec('specs/y.md', { title: 'Rails' })) });
    await page();
    await press('Insert');
    await press('Spec…');
    await fill(field('Find a spec'), 'rot');
    await key(field('Find a spec'), 'Enter');
    expect(attached()).toEqual(['Spec: Token rotation']);
    await press('Remove Token rotation');
    expect(attached()).toEqual([]);
  });

  it('have a spec that an answer has just written', async () => {
    const nodes = [aSpec('specs/x.md', { title: 'Token rotation' })];
    const server = serveChats([aChat('a')], { 'GET /specs/tree': () => specTree(...nodes) });
    await page();
    await write('/create Rails');
    await key(box(), 'Enter');
    nodes.push(aSpec('specs/y.md', { title: 'Rails' }));
    await server.finish();
    await attach('Rails');
    expect(attached()).toEqual(['Spec: Rails']);
  });

  it('are those of the workspace that is open now', async () => {
    let nodes = [aSpec('specs/x.md', { title: 'Token rotation' })];
    serveChats([aChat('a')], { 'GET /specs/tree': () => specTree(...nodes) });
    await page();
    await attach('Token rotation');
    nodes = [aSpec('specs/z.md', { title: 'Elsewhere' })];
    openWorkspace('two', ['/v']);
    await settle();
    expect(attached()).toEqual([]);
    await press('Insert');
    await press('Spec…');
    expect([...document.querySelectorAll('[role="option"]')].map(wordsOf)).toEqual(['Elsewhere']);
  });

  it('are chosen for one new chat, not for the next', async () => {
    const server = serveChats([aChat('a')], { 'GET /specs/tree': specTree(aSpec('specs/x.md', { title: 'Token rotation' })) });
    await page();
    await press('New chat');
    await attach('Token rotation');
    await write('Hello');
    await press('Send');
    expect(server.posted()).toMatchObject([{ focused_spec: 'specs/x.md' }]);
    expect(attached()).toEqual(['Spec: Token rotation']);
    await press('New chat');
    expect(attached()).toEqual([]);
  });
});

describe('an answer', () => {
  it('has the steps of an earlier answer on the page once somebody looks at them', async () => {
    const server = serveChats([aChat('a')]);
    const events = [used('Read', { file_path: '/w/app/main.go' }), used('Bash', { command: 'go test ./...' })].map((e) => JSON.stringify(e)).join('\n');
    server.state.messages.a = [message('user', 'Does it work?'), message('assistant', 'It does.', { events })];
    await page();
    expect(log()).toContain('It does.');
    expect(document.querySelectorAll('.steps li')).toHaveLength(0);
    const work = document.querySelector<HTMLDetailsElement>('[aria-label="Answer"] details')!;
    work.open = true;
    work.dispatchEvent(new Event('toggle'));
    await settle();
    expect(document.querySelectorAll('.steps li')).toHaveLength(2);
  });

  it('says from the first moment what the agent does, and folds the steps at the end', async () => {
    const server = serveChats([aChat('a')]);
    await page();
    await write('Hello');
    await press('Send');
    expect(log()).toContain('Starting the agent');
    await server.print(used('Read', { file_path: '/w/app/auth/token.go' }), { kind: 'used', usage: { input_tokens: 1000, output_tokens: 200 } });
    await wait(150);
    await nextTick();
    expect(log()).toContain('Reading');
    expect(log()).toContain('auth/token.go');
    expect(log()).toContain('1.2k tokens');
    expect(control('Stop')).toBeTruthy();
    const events = [used('Read', { file_path: '/w/app/auth/token.go' }), said('All good.')].map((f) => JSON.stringify(f)).join('\n');
    await server.finish('All good.', { events });
    expect(log()).toContain('1 step: Read');
    expect(log()).toContain('All good.');
    expect(document.querySelector('details')!.open).toBe(false);
    expect(() => control('Stop')).toThrow();
  });

  it('that failed names the cause, leads to the settings and can be asked for again', async () => {
    const server = serveChats([aChat('a')]);
    server.state.messages.a = [message('user', 'Hello', { focused_spec: 'specs/x.md' }), message('assistant', '', {
      events: JSON.stringify({ kind: 'error', code: 'agent_launch_failed', text: 'The agent could not start.', detail: 'exec: not found' }),
    })];
    await page();
    expect(alerts()[0]).toContain('The agent could not start.');
    expect(control('Settings').getAttribute('href')).toBe('/settings?tab=models');
    expect(document.querySelector('details')).toBeNull();
    await press('Retry');
    expect(server.posted()).toMatchObject([{ thread: 'a', message: 'Hello', focused_spec: 'specs/x.md' }]);
  });

  it('that nobody asked for has the tasks above it that it is about, and is not asked for again', async () => {
    const server = serveChats([aChat('a')]);
    const failed = { events: JSON.stringify({ kind: 'error', code: 'agent_launch_failed', text: 'The agent could not start.' }) };
    server.state.messages.a = [
      message('user', 'Do both'), message('assistant', 'Two tasks.'),
      message('system', 'What became of tasks', { news: [{ task: 't1', title: 'Export', state: 'waits' }, { task: 't2', title: 'Import', state: 'landed' }] }),
      message('assistant', '', failed),
    ];
    await page();
    const tasks = [...document.querySelectorAll('[aria-label="Task updates"] a')];
    expect(tasks.map((a) => [a.textContent!.trim(), a.getAttribute('href')])).toEqual([
      ['Waiting Export', '/board?task=t1'], ['Done Import', '/board?task=t2'],
    ]);
    expect(log()).not.toContain('What became of tasks');
    expect(alerts()[0]).toContain('The agent could not start.');
    expect(() => control('Retry')).toThrow();
  });

  it('to comments names them, and asks for the same comments again', async () => {
    const server = serveChats([aChat('a')], { 'POST /comments/send': { threads: [] } });
    const asked = [{ no: 1, thread: 't1', words: '**specs/x.md, line 3**\n\nWhy?' }, { no: 2, thread: 't2', words: '**specs/x.md, line 9**\n\nWhen?' }];
    server.state.messages.a = [
      message('user', '', { comments: asked }), message('assistant', 'Done.\n\n--- comment 1\nBecause.'),
      message('user', '', { comments: asked }), message('assistant', '', { events: JSON.stringify({ kind: 'error', code: 'agent_launch_failed', text: 'The agent could not start.' }) }),
    ];
    await page();
    expect(log()).toContain('specs/x.md, line 3 Why?');
    expect(log()).toContain('Comment 1 Because.');
    expect(log()).not.toContain('---');
    await press('Retry');
    expect(server.sent('POST /comments/send')).toEqual([{ threads: ['t1', 't2'], new: false }]);
    expect(server.posted()).toEqual([]);
  });

  it('that Wallfacer adds a line to is folded like any other', async () => {
    const server = serveChats([aChat('a')]);
    const events = [used('Read', { file_path: '/w/app/main.go' }), said('It shipped.')].map((e) => JSON.stringify(e)).join('\n');
    server.state.messages.a = [message('user', '/wrapup'), message('assistant', 'It shipped.', { events }), message('system', 'The spec is complete now.')];
    await page();
    expect(log()).toContain('It shipped. The spec is complete now.');
    expect(document.querySelectorAll('.steps li')).toHaveLength(0);
  });

  it('can have its change taken back once, also after a reload', async () => {
    const server = serveChats([aChat('a')], { 'POST /agent/undo': { round: 1, summary: 'x', files_reverted: [], workspace: '/w' } });
    server.state.messages.a = [message('user', 'Hello'), message('assistant', 'Changed.', { plan_round: 1 })];
    await page();
    await press('Undo');
    expect(log()).toContain('Changes undone');
    pinia = stores();
    document.body.innerHTML = '';
    await page();
    expect(log()).toContain('Changes undone');
    expect(() => control('Undo')).toThrow();
  });

  it('says that a change was undone although edits of the person went aside', async () => {
    const server = serveChats([aChat('a')], { 'POST /agent/undo': new Refusal(409, 'The change was undone. Your edits are in the stash.', 'chat_undo_edits_stashed', { round: 1 }) });
    server.state.messages.a = [message('user', 'Hello'), message('assistant', 'Changed.', { plan_round: 1 })];
    await page();
    await press('Undo');
    expect(log()).toContain('Changes undone');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The change was undone. Your edits are in the stash.']);
  });

  it('is not an empty chat when the messages could not be loaded', async () => {
    serveChats([aChat('a')], { 'GET /agent/messages': new Refusal(500, 'The disk is full.') });
    await page();
    expect(log()).toContain('The messages could not be loaded.');
    expect(document.body.textContent).not.toContain('What should we work on?');
  });
});

describe('a command that needs no agent', () => {
  it.each([
    { said: '1 task created.', tasks: ['t1'], link: 'Open', to: '/board?task=t1' },
    { said: '2 tasks created.', tasks: ['t1', 't2'], link: 'Open', to: '/board' },
  ])('leads to what it has made: $said', async ({ said: text, tasks, link, to }) => {
    const server = serveChats([aChat('a')]);
    server.state.messages.a = [message('user', '/dispatch'), message('system', text, { tasks })];
    const { router } = await page();
    expect(log()).toContain(`${text} ${link}`);
    await press(link);
    expect(router.currentRoute.value.fullPath).toBe(to);
  });
});

describe('messages that wait', () => {
  const waits = () => document.querySelector('[aria-label="Queued messages"]')?.textContent ?? '';
  it('say for whom, and can be changed and cancelled', async () => {
    const server = serveChats([aChat('a', 'Rail'), aChat('b', 'Docs')]);
    await page();
    await write('first');
    await press('Send');
    await press('New chat');
    await write('second');
    await press('Send');
    expect(openName()).toBe('second');
    expect(waits()).toContain('Waiting for “Rail” to finish.');
    expect(() => control('Stop')).toThrow();
    await press('Edit message');
    expect(waits()).toBe('');
    expect(textIn(box())).toBe('second');
    await write('better');
    await press('Send');
    expect(waits()).toContain('better');
    await press('Remove message');
    expect(textIn(box())).toBe('better');
    await server.finish();
    expect(server.asked.map((m) => m.text)).toEqual(['first']);
  });

  it('with comments alone cannot be changed, only cancelled', async () => {
    serveChats([aChat('a', 'Rail', { waiting: [{ id: 'm1', text: '', sent: '2026-12-01T00:00:00Z', comments: [{ no: 1, thread: 't1' }, { no: 2, thread: 't2' }] }] })]);
    await page();
    expect(waits()).toContain('2 comments');
    expect(() => control('Edit message')).toThrow();
    control('Remove message');
  });

  it('are about the same spec again after they were changed', async () => {
    const server = serveChats([aChat('a')], { 'GET /specs/tree': specTree(aSpec('specs/x.md', { title: 'Rails' }), aSpec('specs/y.md', { title: 'Docs' })) });
    server.state.messages.a = [message('user', 'Hello', { focused_spec: 'specs/x.md' })];
    server.state.busy = 'a';
    server.state.waiting = [{ id: 'w', thread: 'a', text: 'shorten it', focused_spec: 'specs/y.md', sent: '' }];
    await page();
    await press('Edit message');
    await press('Send');
    expect(server.posted()).toMatchObject([{ message: 'shorten it', focused_spec: 'specs/y.md' }]);
  });

  it('say why one was refused', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    await page();
    await write('first');
    await press('Send');
    await write('second');
    await press('Send');
    expect(waits()).toContain('Sent after this answer.');
    server.state.refuse.second = 'The task has started.';
    await server.finish();
    expect(waits()).toContain('Not sent.');
    expect(waits()).toContain('The task has started.');
    expect(useToastStore().toasts).toEqual([]);
  });
});

describe('the list of the chats', () => {
  it('keeps a name that was not saved', async () => {
    serveChats([aChat('a', 'Rail')], { 'PATCH /agent/sessions/a': (b: { name?: string }) => (b.name ? new Refusal(500, 'The disk is full.') : aChat('a', 'Rail')) });
    await page();
    await press('More for “Rail”');
    await press('Rename');
    await fill(field('Chat name'), 'Trains');
    await key(field('Chat name'), 'Enter');
    expect(textIn(field('Chat name'))).toBe('Trains');
    expect(alerts()).toEqual(['The chat was not renamed. The disk is full.']);
  });

  it('asks before the messages are deleted', async () => {
    const server = serveChats([aChat('a', 'Rail')], { 'DELETE /agent/messages': { status: 'cleared' } });
    server.state.messages.a = [message('user', 'Hello'), message('assistant', 'Hi')];
    await page();
    await press('More for “Rail”');
    await press('Clear');
    expect(server.calls.some((c) => c.call.startsWith('DELETE'))).toBe(false);
    useDialogStore().accept();
    await settle();
    expect(server.calls.some((c) => c.call.startsWith('DELETE'))).toBe(true);
    expect(document.body.textContent).toContain('What should we work on?');
  });

  it('archives without a question, restores, and says when the list could not be loaded', async () => {
    const server = serveChats([aChat('a', 'Rail'), aChat('b', 'Docs')]);
    await page();
    await press('More for “Docs”');
    await press('Archive');
    expect(server.state.chats.find((c) => c.id === 'b')!.archived).toBe(true);
    await press(/^Archived/);
    await press('Restore “Docs”');
    expect(openName()).toBe('Docs');
  });

  it('says that the chats could not be loaded', async () => {
    serveChats([], { 'GET /agent/sessions': new Refusal(500, 'The disk is full.') });
    await page();
    expect(document.querySelector('nav[aria-label="Chats"]')!.textContent).toContain('The chats could not be loaded.');
    expect(document.querySelector('nav[aria-label="Chats"]')!.textContent).not.toContain('No chats yet');
  });
});

it('stays at its end while an answer grows, though the browser tells late of the scrolling', async () => {
  let resized = () => {};
  onTestFinished(() => { vi.unstubAllGlobals(); });
  vi.stubGlobal('ResizeObserver', class {
    constructor(tell: () => void) { resized = tell; }
    observe() { /* The test says when. */ }
    disconnect() { /* Nothing goes on. */ }
  });
  const server = serveChats([aChat('a')]);
  server.state.messages.a = [message('user', 'Hello'), message('assistant', 'Hi.')];
  await page();
  const talk = document.querySelector('[role="log"]')!.parentElement!;
  let height = 0;
  Object.defineProperties(talk, { scrollHeight: { get: () => height }, clientHeight: { value: 100 } });
  const grows = (to: number) => { height = to; resized(); };
  grows(500);
  height = 900; // the tasks of the answer
  talk.dispatchEvent(new Event('scroll'));
  grows(900);
  expect(talk.scrollTop).toBe(900);
  talk.scrollTop = 300;
  talk.dispatchEvent(new Event('scroll'));
  grows(1200);
  expect(talk.scrollTop).toBe(300);
});

describe('a chat that goes on elsewhere', () => {
  beforeEach(() => { vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }); });
  afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); });
  /** The list is asked again. */
  async function next() {
    await vi.advanceTimersByTimeAsync(3000);
    await settle();
  }

  it('shows what was said on another device while the page was out of sight', async () => {
    const server = serveChats([aChat('a')]);
    server.state.messages.a = [message('user', 'First question'), message('assistant', 'First answer')];
    let hidden = false;
    vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden);
    await page();
    await next();
    const loads = () => server.calls.filter((c) => c.call === 'GET /agent/messages').length;
    expect(loads()).toBe(1);
    hidden = true;
    server.elsewhere('a', 'Second question', 'Second answer');
    await next();
    hidden = false;
    await next();
    expect(log()).toContain('Second answer');
    // Nothing has happened since.
    await next();
    expect(loads()).toBe(2);
  });

  it('asks for what follows the last message that it has', async () => {
    const server = serveChats([aChat('a')]);
    const at = (minute: number) => ({ timestamp: `2026-04-01T10:0${minute}:00.123456789Z` });
    server.state.messages.a = [message('user', 'First question', at(1)), message('assistant', 'First answer', at(2))];
    await page();
    const again = async () => { server.touch('a'); await next(); };
    const asked = () => server.calls.filter((c) => c.call === 'GET /agent/messages').map((c) => c.query.from);
    server.state.messages.a.push(message('user', 'Second question', at(3)), message('assistant', 'Second answer', at(4)));
    await again();
    expect(asked()).toEqual([undefined, at(2).timestamp]);
    expect(log()).toMatch(/First question.*First answer.*Second question.*Second answer/);
    expect(log().match(/First answer/g)).toHaveLength(1);
    // Somebody has deleted the messages on another device, and asked something new.
    server.state.messages.a = [message('user', 'Something else', at(5))];
    await again();
    expect(log()).toContain('Something else');
    expect(log()).not.toMatch(/First|Second/);
  });

  it('shows an answer once that the server has stored late', async () => {
    const server = serveChats([aChat('a')]);
    await page();
    await write('Hello');
    await key(box(), 'Enter');
    await server.print(said('Half of it'));
    await server.finish('');
    await vi.waitFor(() => { if (useChatStore().busy) throw new Error('still at work'); }, 3000);
    expect(log()).toContain('Half of it');
    server.state.messages.a.push(message('assistant', 'All of it'));
    server.touch('a');
    await next();
    expect(log()).toContain('All of it');
    expect(document.querySelectorAll('[aria-label="Answer"]')).toHaveLength(1);
  });
});

describe('the field on a phone', () => {
  it.each([['a new chat', []], ['a chat', [aChat('a')]]])('is at the foot in %s', async (_, chats) => {
    windowIs(390);
    const server = serveChats(chats);
    await show(withFoot(ChatsPage), { pinia, at: '/projects/first' });
    expect(fieldAtFoot()).toBe(box());
    await write('Hello');
    await press('Send');
    expect(server.posted()).toMatchObject([{ message: 'Hello' }]);
  });

  it('keeps the model out of the way until somebody writes', async () => {
    windowIs(390);
    serveChats([aChat('a')]);
    await show(withFoot(ChatsPage), { pinia, at: '/projects/first' });
    expect(() => control(/^Model/)).toThrow();
    box().focus();
    box().dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await settle();
    await press(/^Model/);
    expect(document.querySelector('[aria-label="Models"]'), 'the list stays, although it has the focus').not.toBeNull();
  });

  it('keeps the model under the finger in Safari, where a press takes the focus from the text', async () => {
    windowIs(390);
    serveChats([aChat('a')]);
    await show(withFoot(ChatsPage), { pinia, at: '/projects/first' });
    box().focus();
    box().dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await settle();
    if (control(/^Model/).dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))) {
      box().dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
      await settle();
    }
    await press(/^Model/);
    expect(document.querySelector('[aria-label="Models"]')).not.toBeNull();
  });
});
