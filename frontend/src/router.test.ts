import { describe, expect, it } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';
import { localRoutes } from './router';
import { NAV_GROUPS } from './shell/nav';

const router = createRouter({ history: createMemoryHistory(), routes: localRoutes });

describe('the addresses of the console', () => {
  it('has a page for every entry of the navigation', () => {
    for (const item of NAV_GROUPS.flatMap((g) => g.items)) {
      expect(router.resolve(item.to).meta.unknown, item.to).toBeUndefined();
    }
  });

  // A page that shows a workspace and lacks the mark shows the data of the
  // last one, or none, where the first-run page belongs.
  it('stands the first-run page in for all but Settings and Docs', () => {
    const open = NAV_GROUPS.flatMap((g) => g.items).filter((i) => !router.resolve(i.to).meta.needsWorkspace);
    expect(open.map((i) => i.id).sort()).toEqual(['docs', 'settings']);
  });

  it('says so when no page has the address', () => {
    expect(router.resolve('/nope').meta.unknown).toBe(true);
  });
});
