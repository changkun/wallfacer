import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { h, nextTick } from 'vue';
import { aChat, message, serveChats } from '../../tests/chat';
import { control, field, fill, key, press, settle, show, stores, textsIn, windowIs, wordsOf } from '../../tests/page';
import BottomBar from '../shell/BottomBar.vue';
import Topbar from '../shell/Topbar.vue';
import ChatPage from './ChatPage.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  serveChats([aChat('a', 'Rail'), aChat('b', 'Docs')]);
});
afterEach(() => { vi.unstubAllGlobals(); });

const list = () => document.querySelector('nav[aria-label="Chats"]');
const edge = () => document.querySelector<HTMLElement>('[role="separator"]')!;
async function drag(from: number, to: number) {
  edge().dispatchEvent(new PointerEvent('pointerdown', { clientX: from, bubbles: true }));
  window.dispatchEvent(new PointerEvent('pointermove', { clientX: to }));
  window.dispatchEvent(new PointerEvent('pointerup', { clientX: to }));
  await nextTick();
}

describe('the list beside the chat', () => {
  it('has a width between its limits, which is remembered', async () => {
    await show(ChatPage, { pinia });
    await drag(248, 348);
    expect(edge().getAttribute('aria-valuenow')).toBe('348');
    await drag(348, 1000);
    expect(edge().getAttribute('aria-valuenow')).toBe('520');
    await drag(520, 420);
    await key(edge(), 'ArrowLeft');
    expect(localStorage.getItem('wallfacer-chat-sessions-width')).toBe('400');
  });

  it('goes away when it is pulled together, and comes back with its width', async () => {
    await show(ChatPage, { pinia });
    await drag(248, 60);
    expect(list()).toBeNull();
    await press('Show chats');
    expect(edge().getAttribute('aria-valuenow')).toBe('248');
  });

});

describe('on a phone', () => {
  const page = { render: () => [h(Topbar), h(ChatPage), h(BottomBar)] };
  const open = () => document.querySelector('h2')?.textContent ?? (document.body.textContent!.includes('What should we work on?') && 'a new one');
  const pages = () => !!document.querySelector('nav[aria-label="Main pages"]');
  beforeEach(() => { windowIs(390); });

  it('begins with a new chat above the pages, whatever was open last, and has the others behind one icon', async () => {
    const { router } = await show(page, { pinia, at: '/chat' });
    expect([!!list(), open(), pages()]).toEqual([false, 'a new one', true]);
    await press('All chats');
    expect([!!list(), pages()]).toEqual([true, false]);
    await press('Docs');
    expect([!!list(), open(), pages()]).toEqual([false, 'Docs', false]);
    await press('Chat', document.querySelector('header')!);
    expect([!!list(), open(), pages()]).toEqual([false, 'a new one', true]);
    router.back();
    await settle();
    expect(open()).toBe('Docs');
  });

  it('goes to the chat that a first message makes', async () => {
    const server = serveChats([]);
    const { router } = await show(page, { pinia, at: '/chat' });
    await fill(field('Message'), 'Add a search');
    await press('Send');
    await vi.waitFor(() => { expect(open()).toBe('Add a search'); });
    expect([router.currentRoute.value.fullPath, pages()]).toEqual(['/chat?view=chat', false]);
    expect(server.asked).toEqual([{ thread: 'made0', text: 'Add a search' }]);
  });

  it('begins again when the open chat is archived', async () => {
    await show(page, { pinia, at: '/chat?view=all' });
    await press('Docs');
    await press('More actions');
    await press('Archive');
    expect(open()).toBe('a new one');
  });

  it('has no tools at a chat of the list, and in the menu of the open one also what it cost', async () => {
    const server = serveChats([aChat('a', 'Rail')]);
    server.state.messages.a = [message('user', 'Hello'), message('assistant', 'Hi.', { events: `${JSON.stringify({ kind: 'result', usage: { input_tokens: 10, output_tokens: 5, cost_usd: 0.42 } })}\n` })];
    await show(page, { pinia, at: '/chat?view=all' });
    expect(() => control('Archive “Rail”')).toThrow();
    await press('Rail');
    expect(wordsOf(document.querySelector('header')!)).not.toContain('$');
    await press('More actions');
    expect([...document.querySelectorAll('[role="menuitem"]')].slice(0, 4).map((m) => textsIn(m))).toEqual(['Cost $0.42', 'Rename', 'Archive', 'Clear']);
  });
});
