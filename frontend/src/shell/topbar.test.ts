import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick } from 'vue';
import type { Workspace } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { useDockStore } from '../terminal/dock';
import { control, openWorkspace, press, show, stores } from '../../tests/page';
import Topbar from './Topbar.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

describe('the top bar', () => {
  it('names the workspace and the page', async () => {
    openWorkspace();
    useWorkspacesStore().workspaces = [{ id: 'one', name: 'demo', folders: ['/srv/demo'] } as Workspace];
    const { host, router } = await show(Topbar, { pinia, at: '/plan' });
    expect(host.querySelector('.crumb')!.textContent).toBe('demo›Plan');
    await router.push('/schedule');
    await nextTick();
    expect(host.querySelector('.crumb')!.textContent).toBe('demo›Schedule');
  });

  it('leads from what is below a page back to it', async () => {
    const { router } = await show(Topbar, { pinia, at: '/shipping' });
    expect(() => control('Shipping')).toThrow();
    await router.push('/shipping/review?number=8');
    await nextTick();
    await press('Shipping');
    expect(router.currentRoute.value.fullPath).toBe('/shipping');
    await router.push('/settings?tab=analytics');
    await nextTick();
    expect(document.querySelector('.crumb')!.textContent).toContain('Analytics');
    expect(() => control('Analytics'), 'a page of the settings is below none').toThrow();
  });

  it('shows the controls of the page while it is there', async () => {
    const ui = useUiStore();
    const { host } = await show(Topbar, { pinia });
    const controls = { template: '<i class="mine" />' };
    ui.setTopbarActions(controls);
    await nextTick();
    expect(host.querySelector('.mine')).not.toBeNull();
    ui.clearTopbarActions(controls);
    await nextTick();
    expect(host.querySelector('.mine')).toBeNull();
  });

  it('opens and closes the terminal and the chat', async () => {
    const { host } = await show(Topbar, { pinia });
    await press('Terminal');
    await press('Chat');
    expect([useDockStore().terminalOpen, useChatWindowStore().open]).toEqual([true, true]);
    expect(host.querySelectorAll('[aria-pressed="true"]')).toHaveLength(2);
    await press('Terminal');
    await press('Chat');
    expect([useDockStore().terminalOpen, useChatWindowStore().open]).toEqual([false, false]);
  });

  it('offers no second chat on a page that is one', async () => {
    useChatWindowStore().pageHasChat = true;
    const { host } = await show(Topbar, { pinia, at: '/chat' });
    expect(host.querySelector('[aria-label="Chat"]')).toBeNull();
  });
});
