// Where the links of the example lead.
import { expect, it } from 'vitest';
import { pageOutside, REPOSITORY } from './outside';

it('opens a page of the repository that exists', () => {
  const opened = ['/pull/38', '/issues/45', '/commit/9c41d7ea9c41d7ea', '/actions/runs/9', '/releases/tag/v0.4.0', '', '/blob/main/README.md'].map((path) => pageOutside(REPOSITORY + path));
  expect(opened).toEqual(['/pulls', '/issues', '/commits/main', '/actions', '/releases', '', '/blob/main/README.md'].map((path) => REPOSITORY + path));
});

it('opens nothing at an address that is made up', () => {
  for (const address of ['https://sentry.example/issues/4107/', 'https://agentlog.latere.example', 'https://meet.example.org/export', 'https://linear.app/agentlog/issue/WEB-112']) expect(pageOutside(address)).toBe('');
  for (const address of ['https://linear.app/settings/api', 'https://docs.github.com/en', 'https://changkun.de/tools/wallfacer/']) expect(pageOutside(address)).toBe(address);
});
