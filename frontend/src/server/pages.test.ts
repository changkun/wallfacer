// What the console of a server leaves out: the pages of a person's own computer.
import { expect, it } from 'vitest';
import { FakeSocket, FakeStream } from '../../tests/page';
import { open, words } from '../../tests/server';

it('has no schedule and no shipping, and leads to neither', async () => {
  for (const address of ['/schedule', '/schedule?tab=routines', '/shipping']) {
    await open(address);
    expect(words()).toContain('Page not found');
  }
  await open('/o/acme');
  const links = [...document.querySelectorAll('a')].map((a) => a.getAttribute('href'));
  expect(links).toContain('/');
  expect(links.filter((to) => /schedule|routines|shipping/.test(to ?? ''))).toEqual([]);
});

it('listens to no messages for the person', async () => {
  await open('/account', { 'GET /api/me/identities': [], 'GET /api/me/computers': [] });
  expect(FakeSocket.all).toEqual([]);
  await open('/o/acme');
  expect(FakeStream.all.map((s) => s.url)).toEqual(['/api/o/acme/board']);
});
