import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick, ref } from 'vue';
import { aChat, serveChats } from '../../tests/chat';
import { alerts, control, key, press, Refusal, settle, show, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { ChatSession, ServerConfig } from '../api/types';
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
  useConfigStore().server = {
    workspace_id: 'w', workspaces: ['/w/app'], default_sandbox: 'claude', sandboxes: ['claude'], sandbox_usable: { claude: true },
  } as unknown as ServerConfig;
});
const box = () => document.querySelector<HTMLTextAreaElement>('textarea[aria-label="Message"]')!;

describe('the chat window', () => {
  it('names the open chat, says which one has a new answer, and changes to it', async () => {
    const server = serveChats([aChat('a', 'Rail'), aChat('b', 'Docs')]);
    useChatWindowStore().show();
    await show(ChatWindow, { pinia });
    const chats = useChatStore();
    await chats.send('b', { text: 'x', harness: '', spec: '' });
    await server.finish();
    await press('Rail');
    expect(control(/^Docs/).textContent).toContain('New answer');
    await press(/^Docs/);
    expect(chats.open).toBe('b');
    await press('Docs');
    await press('New chat');
    expect(document.body.textContent).toContain('What should we work on?');
  });

  it('counts an answer as unseen while it is hidden', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    const store = useChatWindowStore();
    store.show();
    await show(ChatWindow, { pinia });
    await useChatStore().send('a', { text: 'x', harness: '', spec: '' });
    store.show(false);
    await settle();
    await server.finish();
    expect(useChatStore().talk('a').unread).toBe(true);
    store.show();
    await settle();
    expect(useChatStore().talk('a').unread).toBe(false);
  });

  it('sends what other screens want said, once each and in order', async () => {
    const server = serveChats([aChat('a')]);
    const store = useChatWindowStore();
    store.say('first');
    expect(store.open).toBe(true);
    await show(ChatWindow, { pinia });
    store.say('second');
    await settle();
    expect(server.posted().map((m) => m.message)).toEqual(['first']);
    await server.finish();
    expect(server.posted().map((m) => m.message)).toEqual(['first', 'second']);
    expect(store.outbox).toEqual([]);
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

  it('begins a chat for a spec that has none', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    useSpecStore().focusedSpecPath = 'specs/x.md';
    await show(ChatWindow, { pinia, at: '/plan' });
    useChatWindowStore().say('/validate');
    await settle();
    expect(server.posted()).toMatchObject([{ thread: 'made1', focused_spec: 'specs/x.md' }]);
  });

  it('says that a message was refused', async () => {
    serveChats([aChat('a')], { 'POST /api/agent/messages': new Refusal(409, 'The spec has no title.', 'chat_spec_without_title') });
    await show(ChatWindow, { pinia });
    useChatWindowStore().say('/validate');
    await settle();
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The message was not sent. The spec has no title.']);
    expect(box().value).toBe('/validate');
    expect(alerts()).toEqual([]);
  });

  it('is about the prompt of a task while Plan shows it, and makes no chat before the first message', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    useTaskStore().tasks = [aTask({ id: 't1', title: 'Nightly audit' })];
    useSpecStore().focusTask('t1', 'Nightly audit', 'Do it');
    await show(ChatWindow, { pinia, at: '/plan' });
    expect(document.body.textContent).toContain('About the prompt of “Nightly audit”');
    expect(server.sent('POST /api/agent/sessions')).toEqual([]);
    expect(useChatStore().open).toBe('a');
    useChatWindowStore().say('Shorten it');
    await settle();
    expect(server.posted()).toMatchObject([{ thread: 'made1', focused_task: 't1' }]);
    expect(useChatStore().open).toBe('a');
  });

  it('shows the chat that a task has, and lets the person leave it for another one', async () => {
    serveChats([aChat('a', 'Rail'), aChat('t', 'Prompt of Nightly audit', { mode: 'task', task_id: 't1' } as Partial<ChatSession>)]);
    useSpecStore().focusTask('t1', 'Nightly audit', 'Do it');
    await show(ChatWindow, { pinia, at: '/plan' });
    await press('Prompt of Nightly audit');
    await press('Rail');
    expect(control('Rail')).toBeTruthy();
    expect(document.body.textContent).not.toContain('About the prompt');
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
    box().value = '/';
    box().dispatchEvent(new Event('input'));
    await settle();
    expect(document.querySelector('[aria-label="Suggestions"]')).not.toBeNull();
    await key(box(), 'Escape');
    expect(document.querySelector('[aria-label="Suggestions"]')).toBeNull();
    expect(useChatWindowStore().open).toBe(true);
  });

  it('stays away from a page that has a chat of its own', async () => {
    const own = ref(true);
    const page = { setup() { usePageChat(() => own.value); return () => null; } };
    await show(page, { pinia });
    expect(useChatWindowStore().pageHasChat).toBe(true);
    own.value = false;
    await nextTick();
    expect(useChatWindowStore().pageHasChat).toBe(false);
  });
});
