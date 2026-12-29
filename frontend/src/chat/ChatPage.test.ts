import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { h, nextTick } from 'vue';
import { aChat, serveChats } from '../../tests/chat';
import { control, key, press, show, stores, windowIs, wordsOf } from '../../tests/page';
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
    await press('Show the chats');
    expect(edge().getAttribute('aria-valuenow')).toBe('248');
  });

  it('lies over the chat on a narrow screen and closes after a choice', async () => {
    windowIs(390);
    await show(ChatPage, { pinia });
    expect(list()).toBeNull();
    await press('Show the chats');
    await press('Docs');
    expect(list()).toBeNull();
    expect(document.querySelector('.title__name')!.textContent).toBe('Docs');
    await press('Show the chats');
    await key(document.activeElement!, 'Escape');
    expect(list()).toBeNull();
    expect(control('Show the chats')).toBeTruthy();
  });

  it('leaves the bar a word for the chat on a phone, also before it has a name', async () => {
    windowIs(390);
    serveChats([]);
    await show({ render: () => [h(Topbar), h(ChatPage)] }, { pinia, at: '/chat' });
    expect(wordsOf(document.querySelector('header')!)).toContain('New chat');
  });
});
