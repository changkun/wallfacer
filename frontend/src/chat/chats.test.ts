import { beforeEach, describe, expect, it, vi } from 'vitest';
import { aChat, message, said, serveChats } from '../../tests/chat';
import { aKept } from '../../tests/files';
import { openWorkspace, Refusal, settle, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import { useTaskStore } from '../stores/tasks';
import { useToastStore } from '../ui/toast';
import { useChatStore } from './chats';
import { NEW, newAbout } from './talks';

const text = (t: string, over = {}) => ({ text: t, harness: 'claude', spec: '', ...over });
const wait = (ms: number) => new Promise((r) => { setTimeout(r, ms); });

function open() {
  stores();
  openWorkspace('w', ['/w']);
  const chats = useChatStore();
  return chats;
}

describe('the chats', () => {
  beforeEach(() => { vi.restoreAllMocks(); });

  it('send a message, follow the answer once, and show it from the history', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    const chats = open();
    await settle();
    expect(chats.open).toBe('a');
    const [one, two] = [Symbol('page'), Symbol('window')];
    chats.shows(one, 'a');
    chats.shows(two, 'a');

    await chats.send('a', text('Hello', { spec: 'specs/x.md' }));
    expect(server.posted()).toEqual([{ thread: 'a', message: 'Hello', harness: 'claude', focused_spec: 'specs/x.md' }]);
    await server.print(said('Hi there'));
    await wait(150);
    expect(chats.talk('a').answer?.turn.answer).toBe('Hi there');
    expect(server.calls.filter((c) => c.call.endsWith('/stream'))).toHaveLength(1);

    await server.finish('Hi there');
    expect(chats.talk('a').answer).toBeNull();
    expect(chats.talk('a').history.data.value?.map((m) => m.content)).toEqual(['Hello', 'Hi there']);
    expect(chats.busy).toBe('');
    expect(chats.talk('a').unread).toBe(false);
  });

  it('mark an answer as new while nobody sees it', async () => {
    const server = serveChats([aChat('a'), aChat('b')]);
    const chats = open();
    await settle();
    const page = Symbol('page');
    chats.shows(page, 'a');
    await chats.send('a', text('Hello'));
    chats.shows(page, null);
    await server.finish();
    expect(chats.talk('a').unread).toBe(true);
    chats.shows(page, 'a');
    expect(chats.talk('a').unread).toBe(false);
  });

  it('let a message wait, with its spec and harness, and show it answered in its turn', async () => {
    const server = serveChats([aChat('a'), aChat('b')]);
    const chats = open();
    await settle();
    await chats.send('a', text('first'));
    await chats.send('b', text('second', { harness: 'codex', spec: 'specs/y.md' }));
    await chats.send('a', text('third'));
    expect(server.posted()[1]).toEqual({ thread: 'b', message: 'second', harness: 'codex', focused_spec: 'specs/y.md' });
    expect(chats.waiting('b')).toMatchObject([{ text: 'second', harness: 'codex', focused_spec: 'specs/y.md' }]);
    expect(chats.talk('b').sent).toBeNull();
    expect(chats.running).toBe('a');

    await server.finish('One');
    expect(chats.waiting('b')).toEqual([]);
    expect(chats.running).toBe('b');
    expect(chats.talk('b').history.data.value?.map((m) => m.content)).toEqual(['second']);
    await server.finish('Two');
    expect(chats.running).toBe('a');
    await server.finish('Three');
    expect(chats.busy).toBe('');
    expect(chats.talk('a').history.data.value?.map((m) => m.content)).toEqual(['first', 'One', 'third', 'Three']);
    expect(server.asked.map((m) => m.text)).toEqual(['first', 'second', 'third']);
  });

  it('see an answer end at once although the next message of the chat is there already', async () => {
    const server = serveChats([aChat('a')]);
    const chats = open();
    await settle();
    await chats.send('a', text('first'));
    await server.print(said('One'));
    await chats.send('a', text('second'));
    await server.finish('One');
    expect(chats.running).toBe('a');
    expect(chats.talk('a').answer?.turn.answer).toBe('');
    expect(chats.talk('a').history.data.value?.map((m) => m.content)).toEqual(['first', 'One', 'second']);
  });

  it('keep the text over a reload, and find what waits at the server', async () => {
    const server = serveChats([aChat('a')]);
    let chats = open();
    await settle();
    chats.keep('a', { text: 'half a sen' });
    await chats.send('a', text('first'));
    await chats.send('a', text('second'));

    chats = open();
    await settle();
    expect(chats.kept('a').text).toBe('half a sen');
    expect(chats.waiting('a')).toMatchObject([{ text: 'second' }]);
    expect(chats.running).toBe('a');
    await server.finish();
    expect(chats.running).toBe('a');
    expect(server.asked.map((m) => m.text)).toEqual(['first', 'second']);
  });

  it('hand the server what an earlier version let wait in the browser, once and in order', async () => {
    const server = serveChats([aChat('a'), aChat('b')]);
    const old = (message: string, at: number) => ({ id: message, text: message, harness: 'claude', spec: '', at });
    localStorage.setItem('wallfacer-chat:a', JSON.stringify({ text: 'half', waiting: [old('two', 2), old('three', 3)] }));
    localStorage.setItem('wallfacer-chat:b', JSON.stringify({ waiting: [old('one', 1)] }));
    let chats = open();
    await settle();
    expect(server.posted().map((m) => [m.thread, m.message])).toEqual([['b', 'one'], ['a', 'two'], ['a', 'three']]);
    expect(chats.kept('a').text).toBe('half');
    chats = open();
    await settle();
    expect(server.posted()).toHaveLength(3);
    expect(chats.waiting('a').map((m) => m.text)).toEqual(['two', 'three']);
  });

  it('know who is busy when the settings come at the same moment as the list', async () => {
    vi.spyOn(Date, 'now').mockReturnValue(1000);
    const server = serveChats([aChat('a')]);
    server.state.busy = 'a';
    stores();
    const chats = useChatStore();
    await settle();
    openWorkspace('w', ['/w']);
    await settle();
    expect(chats.busy).toBe('a');
  });

  it('let a message wait when another tab was first', async () => {
    const server = serveChats([aChat('a'), aChat('b', 'Docs')]);
    const chats = open();
    await settle();
    server.state.busy = 'b';
    server.state.messages.b = [message('user', 'x')];
    await chats.send('a', text('Hello'));
    expect(chats.waiting('a')).toMatchObject([{ text: 'Hello' }]);
    expect(chats.talk('a').sent).toBeNull();
    expect(chats.busy).toBe('b');
    await server.finish();
    expect(chats.waiting('a')).toEqual([]);
    expect(chats.running).toBe('a');
  });

  it('give a refused message back as the unsent text', async () => {
    serveChats([aChat('a')], { 'POST /agent/messages': new Refusal(409, 'The task has started.', 'chat_task_started') });
    const chats = open();
    await settle();
    await expect(chats.send('a', text('Hello'))).rejects.toThrow('The task has started.');
    expect(chats.kept('a').text).toBe('Hello');
    expect(chats.busy).toBe('');
    expect(chats.talk('a').sent).toBeNull();
  });

  it('say that a message was refused after it had waited, once and with the reason', async () => {
    const server = serveChats([aChat('a'), aChat('b', 'Docs'), aChat('c')]);
    let chats = open();
    await settle();
    await chats.send('a', text('first'));
    await chats.send('b', text('bad'));
    await chats.send('c', text('good'));
    server.state.refuse.bad = 'The spec has no title.';
    await server.finish();
    const told = 'A message in “Docs” was not sent. The spec has no title.';
    expect(chats.waiting('b')).toMatchObject([{ text: 'bad', refused: 'The spec has no title.' }]);
    expect(chats.running).toBe('c');
    await server.finish();
    expect(useToastStore().toasts.map((t) => t.message)).toEqual([told]);
    chats = open();
    await settle();
    expect(useToastStore().toasts).toEqual([]);
  });

  it('put a message that is taken back into the field, and leave the others', async () => {
    const server = serveChats([aChat('a')]);
    const chats = open();
    await settle();
    await chats.send('a', text('first'));
    await chats.send('a', text('second'));
    await chats.send('a', text('third'));
    chats.keep('a', { text: 'half a sen' });
    const [second, third] = chats.waiting('a');
    await chats.takeBack('a', second, true);
    expect(chats.kept('a')).toMatchObject({ text: 'second\n\nhalf a sen' });
    await chats.takeBack('a', third, false);
    expect(chats.kept('a').text).toBe('second\n\nhalf a sen');
    expect(chats.waiting('a')).toEqual([]);
    await server.finish();
    expect(server.asked.map((m) => m.text)).toEqual(['first']);
  });

  it('say that a message could not be taken back, because the agent has it', async () => {
    const server = serveChats([aChat('a')]);
    const chats = open();
    await settle();
    await chats.send('a', text('first'));
    await chats.send('a', text('second'));
    const [second] = chats.waiting('a');
    server.state.waiting = [];
    await expect(chats.takeBack('a', second, true)).rejects.toThrow('The agent has this message already');
    expect(chats.waiting('a')).toEqual([]);
    expect(chats.kept('a').text).toBe('');
  });

  it('make a chat with the first message, and show it although another one is answering', async () => {
    const server = serveChats([aChat('a')]);
    const chats = open();
    await settle();
    await chats.send('a', text('first'));
    chats.choose(NEW);
    await chats.send(NEW, text('What does Rotate do?'));
    expect(chats.open).toBe('made1');
    expect(chats.nameOf('made1')).toBe('What does Rotate do?');
    expect(chats.waiting('made1')).toMatchObject([{ text: 'What does Rotate do?' }]);
    expect(server.asked).toHaveLength(1);
  });

  it('take what is written while the chat is made along', async () => {
    serveChats([]);
    const chats = useChatStore();
    await settle();
    const sent = chats.send('new', { text: 'Hello', harness: '', spec: '' });
    chats.keep('new', { text: 'and more', files: [aKept('f1', 'a.txt')] });
    const id = await sent;
    expect(chats.kept(id)).toMatchObject({ text: 'and more', files: [{ id: 'f1' }] });
    expect(chats.kept('new')).toMatchObject({ text: '', files: [] });
  });

  it('make the chat of a task with its first message, named after the task', async () => {
    const server = serveChats([aChat('a')]);
    const chats = open();
    useTaskStore().tasks = [aTask({ id: 't1', title: 'Nightly audit' })];
    await settle();
    await chats.send(newAbout('t1'), text('Shorten it'));
    expect(server.sent('POST /agent/sessions')).toEqual([{ focused_task: 't1', name: 'Prompt of Nightly audit' }]);
    expect(server.posted()).toEqual([{ thread: 'made1', message: 'Shorten it', harness: 'claude', focused_task: 't1' }]);
  });

  it('wait for the note of an answer that was stopped', async () => {
    const server = serveChats([aChat('a')], { 'POST /agent/messages/interrupt': { status: 'ok' } });
    const chats = open();
    await settle();
    await chats.send('a', text('first'));
    await chats.stop('a');
    expect(chats.talk('a').stopping).toBe(true);
    await server.finish('Half');
    expect(chats.busy).toBe('a');
    server.state.messages.a.push(message('system', 'The reply was stopped before it was complete.'));
    await wait(350);
    await settle();
    expect(chats.busy).toBe('');
    expect(chats.talk('a').stopping).toBe(false);
    expect(chats.talk('a').history.data.value).toHaveLength(3);
  });

  it('remember that a change was undone', async () => {
    serveChats([aChat('a')], { 'POST /agent/undo': { round: 2, summary: 'x', files_reverted: [], workspace: '/w' } });
    let chats = open();
    await settle();
    await chats.undo('a', [1, 2]);
    chats = open();
    await settle();
    expect(chats.kept('a').undone).toEqual([2]);
  });

  it('know of an undo that put edits of the person aside, and say so', async () => {
    serveChats([aChat('a')], { 'POST /agent/undo': new Refusal(409, 'Your edits are in the stash.', 'chat_undo_edits_stashed', { round: 2 }) });
    const chats = open();
    await settle();
    expect(await chats.undo('a', [1, 2])).toBe('Your edits are in the stash.');
    expect(chats.kept('a').undone).toEqual([2]);
  });

  it('forget everything when another workspace is opened', async () => {
    const server = serveChats([aChat('a')]);
    const chats = open();
    await settle();
    await chats.send('a', text('first'));
    server.state.chats = [aChat('z', 'Elsewhere')];
    server.state.active = 'z';
    server.state.busy = '';
    openWorkspace('v', ['/v']);
    await settle();
    expect(chats.busy).toBe('');
    expect(chats.open).toBe('z');
    expect(chats.chats.map((c) => c.id)).toEqual(['z']);
  });

  it('open the next chat when the open one goes to the archive', async () => {
    serveChats([aChat('a', 'Rail'), aChat('b', 'Docs')]);
    const chats = open();
    await settle();
    await chats.setArchived('a', true);
    expect(chats.open).toBe('b');
    expect(chats.archived.map((c) => c.name)).toEqual(['Rail']);
  });
});
