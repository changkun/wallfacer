// What the console of a server leaves out: the pages of a person's own computer.
import { expect, it, vi } from 'vitest';
import { enlarged } from '../ui/diagram/enlarged';
import { aDrawing } from '../../tests/diagrams';
import { control, FakeSocket, FakeStream, press, settle } from '../../tests/page';
import { open, words } from '../../tests/server';

it('has no schedule and no shipping, and leads to neither', async () => {
  for (const address of ['/schedule', '/schedule?tab=routines', '/shipping']) {
    await open(address);
    expect(words()).toContain('Not found');
  }
  await open('/o/acme');
  const links = [...document.querySelectorAll('a')].map((a) => a.getAttribute('href'));
  expect(links).toContain('/');
  expect(links.filter((to) => /schedule|routines|shipping/.test(to ?? ''))).toEqual([]);
});

it('has the mark in its bar as one control, which leads to the start', async () => {
  const { at } = await open('/account', { 'GET /api/me/identities': [], 'GET /api/me/computers': [] });
  const mark = control('Wallfacer', document.querySelector('header')!);
  expect(mark.querySelectorAll('button, a')).toHaveLength(0);
  await press('Wallfacer', document.querySelector('header')!);
  expect(at()).toBe('/o/acme'); // that of the one organization that was open last
});

it('listens to no messages for the person', async () => {
  await open('/account', { 'GET /api/me/identities': [], 'GET /api/me/computers': [] });
  expect(FakeSocket.all).toEqual([]);
  await open('/o/acme');
  expect(FakeStream.all.map((s) => s.url)).toEqual(['/api/o/acme/board']);
});

it('shows a diagram of a comment enlarged', async () => {
  await open('/o/acme');
  enlarged.value = { drawn: aDrawing, pictures: 'own' };
  await settle();
  expect(document.querySelector('[role="dialog"] iframe[title="Diagram"]')).not.toBeNull();
  await press('Close');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

it('begins another page at its top', async () => {
  await open('/o/acme');
  const pane = document.querySelector('.server')!;
  pane.scrollTop = 300;
  await press('Members');
  expect(pane.scrollTop).toBe(0);
});

it('names the menu of the person also where the bar has room for the portrait alone', async () => {
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(390);
  await open('/o/acme');
  const button = document.querySelector('header [aria-haspopup="menu"].person-menu')!;
  expect(button.textContent).not.toContain('Ada');
  expect(button.querySelector('[role="img"]')!.getAttribute('aria-label')).toBe('Ada');
});
