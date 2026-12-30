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
  it('stands the first-run page in for all but Settings with its pages, and Docs', () => {
    const open = PAGES.filter((i) => !router.resolve(i.to).meta.needsWorkspace);
    expect(open.map((i) => i.id).sort()).toEqual(['agents', 'analytics', 'docs', 'settings']);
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

  it('leads from the former tabs of the schedule to the views of its calendar, with the event', async () => {
    const [week] = router.getRoutes().filter((r) => r.path === '/schedule');
    const enter = (address: string) => (week.beforeEnter as unknown as (to: unknown) => unknown)(router.resolve(address));
    expect(enter('/schedule?tab=week&day=2027-01-05&event=e1')).toEqual({ path: '/schedule', query: { view: 'week', day: '2027-01-05', event: 'e1' } });
    expect(enter('/schedule?tab=agenda')).toEqual({ path: '/schedule', query: { view: 'list' } });
    for (const now of ['/schedule', '/schedule?tab=routines', '/schedule?view=week']) expect(enter(now)).toBe(true);
  });

  it('leads from the former address of a fleet to the workflow', async () => {
    expect(await wayOf('/agent-graph')).toEqual(['/settings?tab=agents']);
    expect(await wayOf('/agent-graph?fleet=careful-change&ws=one')).toEqual(['/settings?ws=one&tab=agents&workflow=careful-change']);
  });

  it.each([
    ['/agents', ''], ['/workflows', ''], ['/flows', ''], ['/agents/nonsense', ''], ['/agents/workflow', ''],
    ['/agents/workflow/careful-change', '&workflow=careful-change'], ['/agents/agent/planner', '&agent=planner'],
    ['/agents/new/agent', '&new=agent'], ['/agents/new/workflow/careful-change', '&new=workflow&from=careful-change'],
  ])('leads from the former address %s of the agents to their page in Settings', async (address, rest) => {
    expect(await wayOf(address)).toEqual([`/settings?tab=agents${rest}`]);
  });

  it('keeps what else a former address of the agents names', async () => {
    expect(await wayOf('/agents/new/agent?template=bugs&ws=one')).toEqual(['/settings?template=bugs&ws=one&tab=agents&new=agent']);
    expect(await wayOf('/agents/workflow/team?run=r1')).toEqual(['/settings?run=r1&tab=agents&workflow=team']);
  });

  it('says so when no page has the address', () => {
    expect(router.resolve('/nope').meta.unknown).toBe(true);
  });
});
