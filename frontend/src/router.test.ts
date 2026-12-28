import { describe, expect, it } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';
import { routes } from './router';
import { PAGES } from './shell/nav';

const router = createRouter({ history: createMemoryHistory(), routes });

describe('the addresses of the console', () => {
  it('has a page for every entry of the navigation', () => {
    for (const item of PAGES) {
      expect(router.resolve(item.to).meta.unknown, item.to).toBeUndefined();
    }
  });

  // A page that shows a workspace and lacks the mark shows the data of the
  // last one, or none, where the first-run page belongs.
  it('stands the first-run page in for all but Settings with Analytics, and Docs', () => {
    const open = PAGES.filter((i) => !router.resolve(i.to).meta.needsWorkspace);
    expect(open.map((i) => i.id).sort()).toEqual(['analytics', 'docs', 'settings']);
  });

  /** Where an address leads to. The way is stopped there, since the page itself takes seconds to load. */
  async function wayOf(address: string) {
    const ways: string[] = [];
    const stop = router.beforeEach((to) => { ways.push(to.fullPath); return false; });
    await router.push(address);
    stop();
    return ways;
  }

  it('leads from the former address of the board to the board', async () => {
    expect(await wayOf('/dashboard?task=1')).toEqual(['/board?task=1']);
  });

  it('leads from the former address of Analytics to its page in Settings, with what was chosen', async () => {
    expect(await wayOf('/analytics')).toEqual(['/settings?tab=analytics']);
    expect(await wayOf('/analytics?tab=usage&days=90')).toEqual(['/settings?days=90&tab=analytics']);
    for (const time of ['time', 'timing']) expect(await wayOf(`/analytics?tab=${time}&days=7`)).toEqual(['/settings?days=7&tab=analytics&view=time']);
  });

  it('leads from the former address of a fleet to the workflow', async () => {
    expect(await wayOf('/agent-graph')).toEqual(['/agents']);
    expect(await wayOf('/agent-graph?fleet=careful-change')).toEqual(['/agents/workflow/careful-change']);
    expect(await wayOf('/workflows')).toEqual(['/agents']);
    expect(router.resolve('/agents/new/workflow/careful-change').meta.needsWorkspace).toBe(true);
  });

  it('says so when no page has the address', () => {
    expect(router.resolve('/nope').meta.unknown).toBe(true);
  });
});
