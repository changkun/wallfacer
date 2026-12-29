// The history of a repository as a wall: a release is a finished course, and what is not
// released the open ones on top.
import { expect, it } from 'vitest';
import { press } from '../../tests/page';
import { aPage, aPull, aRepository, openShipping, work } from '../../tests/shipping';

const release = (tag: string, commits: number) => ({ tag, at: '2026-10-02T10:00:00Z', tasks: 1, url: '', commits, kinds: [] });
const wall = () => document.querySelector('[aria-label="Releases and what comes next"]')!;
const coursesOf = (tag: string) => [...wall().querySelectorAll('a')].find((a) => a.getAttribute('aria-label')!.startsWith(`${tag},`))!.querySelectorAll('.wall__row').length;
const open = () => [...wall().querySelectorAll<HTMLElement>('.wall__open > .wall__course')].map((c) => parseFloat(c.style.width.replace('calc(', '')) / 100);

it('each release is as high as it had commits, the newest on top', async () => {
  await openShipping(aPage({ repositories: [aRepository({ waiting_total: 154, releases: [release('v0.4.0', 96), release('v0.3.2', 11), release('v0.3.0', 121)] })] }));
  expect([...wall().querySelectorAll('.wall__release')].map((a) => a.getAttribute('aria-label')!.replace(/, [^,]*$/, ''))).toEqual(['v0.4.0, 96 commits', 'v0.3.2, 11 commits', 'v0.3.0, 121 commits']);
  expect(coursesOf('v0.3.2')).toBe(1);
  expect(coursesOf('v0.3.0')).toBeGreaterThan(1);
  // The open courses have the size of what is not released, by the same measure.
  const each = 121 / coursesOf('v0.3.0');
  expect(open().reduce((n, l) => n + l, 0) * each).toBeGreaterThan(154 * 0.75);
  expect(open().reduce((n, l) => n + l, 0) * each).toBeLessThan(154 * 1.25);
  expect(open().at(-1)).toBeLessThan(open()[0]!);
});

it('has no open course when everything is released', async () => {
  await openShipping(aPage({ repositories: [aRepository({ waiting: [], waiting_total: 0 })] }));
  expect(open()).toEqual([]);
  expect(wall().querySelectorAll('.wall__release')).toHaveLength(1);
});

it('what waits for the person hangs over it first, and leads to its page', async () => {
  const { router } = await openShipping(aPage({
    repositories: [aRepository({ waiting_total: 154 })],
    coming: [work('Broken export', { pull: aPull({ number: 8, checks: { passed: 1, failed: 1, running: 0, no_result: 0 } }) })],
    others: [work('', { task: null, pull: aPull({ number: 9, title: 'Dark colors', waits_for_me: true }) })],
  }));
  const hanging = [...wall().querySelectorAll('.wall__coming')];
  expect(hanging.map((c) => [c.textContent, c.getAttribute('aria-label')])).toEqual([['#9', 'Dark colors: Waits for your review'], ['#8', 'Broken export: 1 of 2 checks failed']]);
  await press(/^Dark colors: /);
  expect(router.currentRoute.value.path).not.toBe('/shipping');
});

it('a release opens the releases', async () => {
  const { router } = await openShipping(aPage());
  await press(/^v0\.7\.0,/);
  expect(router.currentRoute.value.query.tab).toBe('releases');
});
