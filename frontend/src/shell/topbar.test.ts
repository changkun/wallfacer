import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick } from 'vue';
import type { Workspace } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { useWorkspacesStore } from '../stores/workspaces';
import { useDockStore } from '../terminal/dock';
import { useSubject } from '../chat/subject';
import { control, openWorkspace, press, show, stores, windowIs, wordsOf } from '../../tests/page';
import Topbar from './Topbar.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

describe('the top bar', () => {
  it('names the page, and not the workspace, which the rail names', async () => {
    openWorkspace();
    useWorkspacesStore().workspaces = [{ id: 'one', name: 'demo', folders: ['/srv/demo'] } as Workspace];
    const { host, router } = await show(Topbar, { pinia, at: '/plan' });
    expect(wordsOf(host)).toBe('Plan');
    expect(host.querySelector('h1')!.textContent).toBe('Plan');
    await router.push('/schedule');
    await nextTick();
    expect(host.querySelector('h1')!.textContent).toBe('Schedule');
  });

  it('leads from what is below a page back to it', async () => {
    const { host, router } = await show(Topbar, { pinia, at: '/shipping' });
    expect(() => control('Shipping')).toThrow();
    await router.push('/shipping/review?number=8');
    await nextTick();
    await press('Shipping');
    expect(router.currentRoute.value.fullPath).toBe('/shipping');
    await router.push('/settings?tab=analytics');
    await nextTick();
    expect(wordsOf(host), 'the page has the name of its part').toBe('Settings');
    expect(() => control('Settings'), 'a page of the settings is below none').toThrow();
  });

  it('opens and closes the terminal and the chat', async () => {
    const { host } = await show(Topbar, { pinia });
    expect([...host.querySelectorAll('button')].map((b) => b.getAttribute('aria-label'))).toEqual(['Chat', 'Terminal']);
    await press('Terminal');
    await press('Chat');
    expect([useDockStore().terminalOpen, useChatWindowStore().open]).toEqual([true, true]);
    expect(host.querySelectorAll('[aria-pressed="true"]')).toHaveLength(2);
    await press('Terminal');
    await press('Chat');
    expect([useDockStore().terminalOpen, useChatWindowStore().open]).toEqual([false, false]);
  });

  it('has them in its menu on a phone', async () => {
    windowIs(390);
    const { host } = await show(Topbar, { pinia });
    expect(host.querySelectorAll('button')).toHaveLength(1);
    await press('More actions');
    expect([...document.querySelectorAll('[role="menuitemcheckbox"], [role="menuitem"]')].map((m) => wordsOf(m)).join()).toMatch(/^Chat.*,Terminal/);
    await press('Terminal');
    expect(useDockStore().terminalOpen).toBe(true);
  });

  it('offers the chat about what the page shows on a phone too', async () => {
    windowIs(390);
    const Page = { components: { Topbar }, setup() { useSubject(() => ({ kind: 'file', id: 'a', name: 'a.go', give: async () => ({ text: '@a.go' }) })); }, template: '<Topbar />' };
    await show(Page, { pinia, at: '/files' });
    await press('More actions');
    await press('Chat about this');
    expect(useChatWindowStore().open).toBe(true);
  });

  it.each([
    ['/notes', 'Ideas', 'Notes', 'Whiteboard'], ['/whiteboard', 'Ideas', 'Whiteboard', 'Notes'],
    ['/files?file=a.go', 'Library', 'Files', 'Artifacts'], ['/artifacts', 'Library', 'Artifacts', 'Files'],
  ])('has at %s the pages of %s as tabs, and %s, which is open, is the name', async (at, group, name, other) => {
    const { host, router } = await show(Topbar, { pinia, at });
    const tabs = () => [...host.querySelectorAll(`nav[aria-label="${group}"] a`)];
    expect(tabs().map((a) => a.textContent)).toEqual(group === 'Ideas' ? ['Notes', 'Whiteboard'] : ['Files', 'Artifacts']);
    expect(tabs().filter((a) => a.getAttribute('aria-current') === 'page').map((a) => a.textContent)).toEqual([name]);
    expect([...host.querySelectorAll('h1')].map((h) => h.textContent)).toEqual([name]);
    await press(other, host);
    expect(router.currentRoute.value.path).toBe(`/${other.toLowerCase()}`);
    expect(host.querySelector('h1')!.textContent).toBe(other);
  });

  it('leaves the name of a project to its page', async () => {
    const { host, router } = await show(Topbar, { pinia, at: '/projects/p1' });
    expect(host.querySelector('.topbar__name')).toBeNull();
    await router.push('/projects');
    await nextTick();
    expect(host.querySelector('h1')!.textContent).toBe('Projects');
  });

  it('offers no second chat on a page that is one', async () => {
    useChatWindowStore().pageHasChat = true;
    const { host } = await show(Topbar, { pinia, at: '/projects/first' });
    expect(host.querySelector('[aria-label="Chat"]')).toBeNull();
  });
});
