import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { aChat, serveChats } from '../../tests/chat';
import { control, key, press, show, stores } from '../../tests/page';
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
    expect(edge().getAttribute('aria-valuenow')).toBe('480');
    await drag(480, 380);
    await key(edge(), 'ArrowLeft');
    expect(localStorage.getItem('wallfacer-chat-sessions-width')).toBe('364');
  });

  it('goes away when it is pulled together, and comes back with its width', async () => {
    await show(ChatPage, { pinia });
    await drag(248, 60);
    expect(list()).toBeNull();
    await press('Show the chats');
    expect(edge().getAttribute('aria-valuenow')).toBe('248');
  });

  it('lies over the chat on a narrow screen and closes after a choice', async () => {
    vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener() {}, removeEventListener() {} }));
    await show(ChatPage, { pinia });
    expect(list()).toBeNull();
    await press('Show the chats');
    await press('Docs');
    expect(list()).toBeNull();
    expect(document.querySelector('h1')!.textContent).toBe('Docs');
    await press('Show the chats');
    await key(document.activeElement!, 'Escape');
    expect(list()).toBeNull();
    expect(control('Show the chats')).toBeTruthy();
  });
});
