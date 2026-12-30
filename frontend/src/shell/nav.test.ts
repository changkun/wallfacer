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

  it('takes the address of a project for that of the projects', () => {
    expect(['/projects', '/projects/first', '/projects/p1?chat=c'].map((a) => pageOf(a)?.label)).toEqual(['Projects', 'Projects', 'Projects']);
  });

  it('knows Analytics and Agents, which are among the settings, from the others', () => {
    expect(pageOf('/settings?tab=agents&workflow=implement')?.label).toBe('Agents');
    expect(pageOf('/settings?tab=analytics&days=7')?.label).toBe('Analytics');
    expect(pageOf('/settings?tab=models')?.label).toBe('Settings');
    expect(pageOf('/settings')?.label).toBe('Settings');
  });

  it('names no page for an address nobody has', () => {
    expect(pageOf('/nope')).toBeUndefined();
    expect(pageOf('/boards')).toBeUndefined();
  });
});
