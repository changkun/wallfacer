import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick, ref } from 'vue';
import { aChat, attach, serveChats, specTree } from '../../tests/chat';
import { fieldAtFoot } from '../../tests/foot';
import { settingsWith } from '../../tests/models';
import { alerts, control, field, fill, key, press, Refusal, settle, show, stores, textIn, windowIs, wordsOf } from '../../tests/page';
import { aSpec } from '../../tests/specs';
import { aTask } from '../../tests/task';
import type { ChatSession } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { useToastStore } from '../ui/toast';
import ChatWindow from './ChatWindow.vue';
import { useChatStore } from './chats';
import { useChatWindowStore, usePageChat } from './chatWindow';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});
const box = () => field('Message');

describe('the chat window', () => {
  it('names the open chat, says which one has a new answer, and changes to it', async () => {
    const server = serveChats([aChat('a', 'Rail'), aChat('b', 'Docs')]);
    useChatWindowStore().show();
    await show(ChatWindow, { pinia });
    const chats = useChatStore();
    await chats.send('b', { text: 'x', model: '', spec: '' });
    await server.finish();
    await press('Rail');
    expect(control(/^Docs/).textContent).toContain('Unread');
    await press(/^Docs/);
    expect(chats.open).toBe('b');
    await press('Docs');
    await press('New');
    expect(document.body.textContent).toContain('What should we work on?');
  });

  it('opens on the chat that was used last, and after an hour on a new one', async () => {
    const opened = async (minutes: number) => {
      document.body.replaceChildren();
      localStorage.clear();
      pinia = stores();
      serveChats([aChat('a', 'Rail', { updated: new Date(Date.now() - minutes * 60_000).toISOString() })]);
      useChatWindowStore().show();
      await show(ChatWindow, { pinia });
      return document.querySelector('.title__switch')!.textContent;
    };
    expect([await opened(70), await opened(50)]).toEqual(['New chat', 'Rail']);
  });

  it('has the field at its foot on a phone, also in a new chat', async () => {
    windowIs(390);
    serveChats([]);
    useChatWindowStore().show();
    await show(ChatWindow, { pinia });
    expect(fieldAtFoot()).toBe(box());
    expect(document.querySelector('.chat-window')!.contains(box())).toBe(true);
  });

  it('counts an answer as unseen while it is hidden', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    const store = useChatWindowStore();
    store.show();
    await show(ChatWindow, { pinia });
    await useChatStore().send('a', { text: 'x', model: '', spec: '' });
    store.show(false);
    await settle();
    await server.finish();
    expect(useChatStore().talk('a').unread).toBe(true);
    store.show();
    await settle();
    expect(useChatStore().talk('a').unread).toBe(false);
  });

  it('goes with the finger that pulls its header, until that is lifted', async () => {
    serveChats([aChat('a', 'Rail')]);
    useChatWindowStore().show();
    await show(ChatWindow, { pinia });
    const left = () => Number.parseInt(document.querySelector<HTMLElement>('[aria-label="Chat"]')!.style.left, 10);
    const from = left();
    const finger = async (name: string, pointerId: number, clientX: number) => {
      (name === 'pointerdown' ? document.querySelector('header')! : window).dispatchEvent(new PointerEvent(name, { pointerId, clientX, bubbles: true }));
      await nextTick();
    };
    await finger('pointerdown', 1, 500);
    await finger('pointermove', 1, 400);
    expect(left()).toBe(from - 100);
    await finger('pointermove', 2, 900);
    await finger('pointerup', 2, 900);
    expect(left()).toBe(from - 100);
    await finger('pointermove', 1, 380);
    await finger('pointerup', 1, 380);
    await finger('pointermove', 1, 100);
    expect(left()).toBe(from - 120);
    expect(JSON.parse(localStorage.getItem('wallfacer-chat-window-frame')!).x).toBe(from - 120);
  });

  it('has what was said on another device when it is opened again', async () => {
    const server = serveChats([aChat('a')]);
    const store = useChatWindowStore();
    store.show();
    await show(ChatWindow, { pinia });
    store.show(false);
    await settle();
    server.elsewhere('a', 'Second question', 'Second answer');
    await useChatStore().list.reload();
    expect(document.body.textContent).not.toContain('Second answer');
    store.show();
    await settle();
    expect(document.body.textContent).toContain('Second answer');
  });

  it('sends what other screens want said, once each and in order', async () => {
    const server = serveChats([aChat('a')]);
    const store = useChatWindowStore();
    store.say('first');
    expect(store.open).toBe(true);
    await show(ChatWindow, { pinia });
    store.say('second');
    await settle();
    expect(server.asked.map((m) => m.text)).toEqual(['first']);
    await server.finish();
    expect(server.asked.map((m) => m.text)).toEqual(['first', 'second']);
    expect(store.outbox).toEqual([]);
  });

  it('begins a chat of its own with a question about what a page shows', async () => {
    const server = serveChats([aChat('a')]);
    await show(ChatWindow, { pinia });
    useChatWindowStore().ask({ text: 'What does it do?', files: [] });
    await settle();
    const [{ thread, message }] = server.posted();
    expect([message, thread === 'a']).toEqual(['What does it do?', false]);
    expect(useChatStore().open).toBe(thread);
  });

  it('says it about the spec on the page, in a chat of this spec', async () => {
    const server = serveChats([aChat('a', 'Rail'), aChat('b', 'Docs')]);
    useSpecStore().focusedSpecPath = 'specs/x.md';
    useChatStore().keep('b', { spec: 'specs/x.md' });
    const store = useChatWindowStore();
    await show(ChatWindow, { pinia, at: '/plan' });
    store.say('/break-down');
    await settle();
    expect(server.posted()).toMatchObject([{ thread: 'b', message: '/break-down', focused_spec: 'specs/x.md' }]);
    expect(useChatStore().open).toBe('b');
  });

  it('shows the chat about the spec on the page when it is opened there', async () => {
    serveChats([aChat('a', 'Rail'), aChat('b', 'Docs'), aChat('c', 'Older docs')]);
    const { focusSpec } = useSpecStore();
    const chats = useChatStore();
    for (const id of ['b', 'c']) chats.keep(id, { spec: 'specs/x.md' });
    const reopen = async () => {
      const store = useChatWindowStore();
      if (store.open) store.toggle();
      store.toggle();
      await settle();
      return chats.open;
    };
    focusSpec('specs/x.md');
    const { router } = await show(ChatWindow, { pinia, at: '/plan' });
    expect(await reopen()).toBe('b');
    // One about it that is open already stays, and one without a chat begins one.
    chats.choose('c');
    expect(await reopen()).toBe('c');
    focusSpec('specs/y.md');
    expect(await reopen()).toBe('new');
    // On another page it is the chat that was open last.
    chats.choose('a');
    await router.push('/board');
    expect(await reopen()).toBe('a');
  });

  it('keeps a message that is begun about what it was begun for', async () => {
    const server = serveChats([aChat('a', 'Rail')], { 'GET /specs/tree': specTree(aSpec('specs/x.md', { title: 'Limits' }), aSpec('specs/y.md', { title: 'Export' })) });
    const { focusSpec } = useSpecStore();
    focusSpec('specs/x.md');
    useChatWindowStore().show();
    await show(ChatWindow, { pinia, at: '/plan' });
    const about = () => wordsOf(document.querySelector('[aria-label="Attached"]')!);
    expect(about()).toBe('Spec: Limits');
    await fill(box(), 'Is this enough?');
    focusSpec('specs/y.md');
    await settle();
    expect(about()).toBe('Spec: Limits');
    expect(JSON.parse(localStorage.getItem('wallfacer-chat:a')!).writtenFor).toBe('specs/x.md');
    // So does what the person has chosen since.
    await attach('Export');
    focusSpec('specs/x.md');
    await settle();
    expect(about()).toBe('Spec: Export');
    await press('Send');
    expect(server.posted()).toMatchObject([{ thread: 'a', focused_spec: 'specs/y.md' }]);
    expect(about()).toBe('Spec: Limits');
  });

  it('begins a chat for a spec that has none', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    useSpecStore().focusedSpecPath = 'specs/x.md';
    await show(ChatWindow, { pinia, at: '/plan' });
    useChatWindowStore().say('/validate');
    await settle();
    expect(server.posted()).toMatchObject([{ thread: 'made1', focused_spec: 'specs/x.md' }]);
  });

  it('begins a new message for the person, after what they have not sent yet', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    await show(ChatWindow, { pinia });
    useChatWindowStore().begin({ text: '/create ' });
    await settle();
    expect(useChatStore().open).toBe('new');
    expect(control('Remove New spec')).toBeTruthy();
    await fill(box(), 'Two people edit one entry.');
    useChatWindowStore().begin({ text: 'Look at this.' });
    await settle();
    expect(textIn(box())).toBe('Two people edit one entry.\n\nLook at this.');
    expect(() => control('Remove New spec')).toThrow();
    useChatWindowStore().begin({ text: '/create ' });
    await settle();
    expect(useChatStore().kept('new').text).toBe('/create Two people edit one entry.\n\nLook at this.');
    expect(server.calls.filter((c) => c.call.startsWith('POST'))).toEqual([]);
  });

  it('says that a message was refused', async () => {
    serveChats([aChat('a')], { 'POST /agent/messages': new Refusal(409, 'The spec has no title.', 'chat_spec_without_title') });
    await show(ChatWindow, { pinia });
    useChatWindowStore().say('/validate');
    await settle();
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The message was not sent. The spec has no title.']);
    expect(textIn(box())).toBe('/validate');
    expect(alerts()).toEqual([]);
  });

  it('is about the prompt of a task while Plan shows it, and makes no chat before the first message', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    useTaskStore().tasks = [aTask({ id: 't1', title: 'Nightly audit' })];
    useSpecStore().focusTask('t1', 'Nightly audit');
    await show(ChatWindow, { pinia, at: '/plan' });
    expect(document.body.textContent).toContain('Task: Nightly audit');
    expect(server.sent('POST /agent/sessions')).toEqual([]);
    expect(useChatStore().open).toBe('a');
    useChatWindowStore().say('Shorten it');
    await settle();
    expect(server.posted()).toMatchObject([{ thread: 'made1', focused_task: 't1' }]);
    expect(useChatStore().open).toBe('a');
  });

  it('shows the chat that a task has, and lets the person leave it for another one', async () => {
    serveChats([aChat('a', 'Rail'), aChat('t', 'Task: Nightly audit', { mode: 'task', task_id: 't1' } as Partial<ChatSession>)]);
    useSpecStore().focusTask('t1', 'Nightly audit');
    await show(ChatWindow, { pinia, at: '/plan' });
    await press('Task: Nightly audit');
    await press('Rail');
    expect(control('Rail')).toBeTruthy();
    expect(document.body.textContent).not.toContain('About the task');
  });

  it('closes with Escape, stays closed at the next visit, and gives the focus back', async () => {
    serveChats([aChat('a')]);
    const opener = document.body.appendChild(document.createElement('button'));
    await show(ChatWindow, { pinia });
    opener.focus();
    useChatWindowStore().show();
    await settle();
    expect(document.activeElement).toBe(box());
    await key(box(), 'Escape');
    expect(useChatWindowStore().open).toBe(false);
    expect(document.activeElement).toBe(opener);
    stores();
    expect(useChatWindowStore().open).toBe(false);
  });

  it('leaves Escape to the menu that is open in it', async () => {
    serveChats([aChat('a')]);
    useChatWindowStore().show();
    await show(ChatWindow, { pinia });
    await fill(box(), '/');
    expect(document.querySelector('[aria-label="Suggestions"]')).not.toBeNull();
    await key(box(), 'Escape');
    expect(document.querySelector('[aria-label="Suggestions"]')).toBeNull();
    expect(useChatWindowStore().open).toBe(true);
  });

  it('stays away from a page that has a chat of its own', async () => {
    const own = ref(true);
    const page = { setup() { usePageChat(() => own.value); return () => null; } };
    await show(page, { pinia });
    const chat = useChatWindowStore();
    expect(chat.pageHasChat).toBe(true);
    chat.say('Go on');
    chat.begin({ text: 'Export the ' });
    expect(chat.open).toBe(false);
    own.value = false;
    await nextTick();
    expect(chat.pageHasChat).toBe(false);
    chat.say('Go on');
    expect(chat.open).toBe(true);
  });
});
