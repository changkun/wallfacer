import { describe, expect, it } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';
import { pageOf as pageOfRoute } from './nav';

const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:rest(.*)*', component: {} }] });
const pageOf = (address: string) => pageOfRoute(router.resolve(address));

describe('pageOf', () => {
  it('names the page of an address', () => {
    expect(pageOf('/board')?.label).toBe('Board');
    expect(pageOf('/docs/guide/usage')?.label).toBe('Docs');
  });

  it('knows Analytics, which is one of the settings, from the others', () => {
    expect(pageOf('/settings?tab=analytics&days=7')?.label).toBe('Analytics');
    expect(pageOf('/settings?tab=models')?.label).toBe('Settings');
    expect(pageOf('/settings')?.label).toBe('Settings');
  });

  it('names no page for an address nobody has', () => {
    expect(pageOf('/nope')).toBeUndefined();
    expect(pageOf('/boards')).toBeUndefined();
  });
});
