// Signing in: who comes from where, and what is said when it did not work.
import { expect, it } from 'vitest';
import { alerts, control, press } from '../../tests/page';
import { ADA, nobody, open, words } from '../../tests/server';

const link = (name: string) => control(name).getAttribute('href');

it('asks whoever is not signed in to sign in, and comes back to the page they asked for', async () => {
  const { at } = await open('/o/acme', { 'GET /api/me/profile': nobody });
  expect(at()).toBe('/signin?return=/o/acme');
  expect(link('Continue with Google')).toBe('/signin/google?return=%2Fo%2Facme');
  expect(link('Continue with Company')).toBe('/signin/company?return=%2Fo%2Facme');
});

it.each(['//evil.test/', '/\\evil.test', 'https://evil.test/', 'evil'])('does not lead to %s after the sign-in', async (address) => {
  const asked = `/signin?return=${encodeURIComponent(address)}`;
  await open(asked, { 'GET /api/me/profile': nobody });
  expect(link('Continue with Google')).toBe('/signin/google?return=%2F');
});

it('goes on at once when somebody is signed in already', async () => {
  const { at } = await open('/signin?return=/o/chess');
  expect(at()).toBe('/o/chess');
});

it('says why a sign-in did not work', async () => {
  await open('/signin?failed=declined', { 'GET /api/me/profile': nobody });
  expect(alerts()).toEqual(['The sign-in was cancelled.']);
});

it('has a sentence for a reason it does not know', async () => {
  await open('/signin?failed=something_new', { 'GET /api/me/profile': nobody });
  expect(alerts()[0]).toMatch(/^The sign-in did not work\./);
});

it('says that nobody can sign in where no service is set up', async () => {
  await open('/signin', { 'GET /api/me/profile': nobody, 'GET /api/signin': [] });
  expect(words()).toContain('This server has no way to sign in yet.');
});

it('says when the account could not be loaded, and tries again', async () => {
  let there = false;
  const { at } = await open('/', { 'GET /api/me/profile': () => { if (there) return ADA; throw new TypeError('fetch failed'); } });
  expect(alerts()[0]).toContain('Your account could not be loaded.');
  there = true;
  await press('Try again');
  expect(at()).toBe('/o/acme');
});

it('asks to sign in again when the session has ended meanwhile', async () => {
  const { at } = await open('/o/acme?tab=members', { 'GET /api/o/acme/members': nobody });
  expect(at()).toBe('/signin?return=/o/acme?tab=members');
});

it('signs out', async () => {
  const { at, sent } = await open('/account', { 'POST /api/signout': null, 'GET /api/me/identities': [], 'GET /api/me/computers': [] });
  await press('Acme', document.querySelector('header')!);
  await press('Sign out');
  expect(sent('POST /api/signout')).toHaveLength(1);
  expect(at()).toBe('/signin?return=/account');
});
