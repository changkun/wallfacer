import { beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick, ref } from 'vue';
import { control, press, settle, show, stores } from '../../tests/page';

const { session } = vi.hoisted(() => ({
  session: { sendMessage: vi.fn(), switchToThread: vi.fn(), createThread: vi.fn(), onInterrupt: vi.fn() } as Record<string, unknown>,
}));
vi.mock('./useChatSession', () => ({ useChatSession: () => session }));
vi.mock('./ChatMessageList.vue', () => ({ default: { template: '<div />' } }));
vi.mock('./ChatComposer.vue', () => ({ default: { template: '<div />' } }));

import { useAgentStore } from './agentSession';
import ChatWindow from './ChatWindow.vue';
import { useChatWindowStore, usePageChat } from './chatWindow';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  vi.clearAllMocks();
  Object.assign(session, { draft: ref(false), streaming: ref(false), primaryModel: ref('') });
  pinia = stores();
  const agents = useAgentStore();
  agents.threads = { a: { id: 'a', name: 'Rail' }, b: { id: 'b', name: 'Docs', unread: true } } as never;
  agents.threadOrder = ['a', 'b'];
  agents.activeThreadId = 'a';
});

describe('the chat window', () => {
  it('names the open chat and changes to another one', async () => {
    await show(ChatWindow, { pinia });
    await press('Rail');
    expect(control(/^Docs/).textContent).toContain('new reply');
    await press(/^Docs/);
    expect(session.switchToThread).toHaveBeenCalledWith('b');
    await press('Rail');
    await press('New chat');
    expect(session.createThread).toHaveBeenCalledOnce();
  });

  it('sends what other screens want said, once each', async () => {
    const store = useChatWindowStore();
    store.say('first');
    expect(store.open).toBe(true);
    await show(ChatWindow, { pinia });
    store.say('second');
    await settle();
    expect((session.sendMessage as ReturnType<typeof vi.fn>).mock.calls).toEqual([['first'], ['second']]);
    expect(store.outbox).toEqual([]);
  });

  it('closes, and stays closed at the next visit', async () => {
    useChatWindowStore().show();
    await show(ChatWindow, { pinia });
    await press('Close the chat');
    expect(useChatWindowStore().open).toBe(false);
    stores();
    expect(useChatWindowStore().open).toBe(false);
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
