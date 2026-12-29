// What a person has on a server: their name, the ways to sign in, and the
// computers that act for them.
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Computer, SignInIdentity } from '../api/types';
import { alerts, control, field, fill, press, Refusal } from '../../tests/page';
import { ADA, open, words } from '../../tests/server';

const GOOGLE: SignInIdentity = { id: 'g', service: 'Google', email: 'ada@example.test', added: '2026-12-01T10:00:00Z' };
const COMPANY: SignInIdentity = { id: 'c', service: 'Company', name: 'Ada at work', added: '2026-12-02T10:00:00Z' };
const STUDIO: Computer = { id: 's', name: 'studio', organization: 'Acme', created: '2026-12-01T10:00:00Z', seen: '2026-12-01T10:00:00Z' };
const ACCOUNT = { 'GET /api/me/identities': [GOOGLE], 'GET /api/me/computers': [STUDIO] };

const row = (text: string) => [...document.querySelectorAll('.row')].find((r) => r.textContent!.includes(text))!;

it('changes the name', async () => {
  let me = ADA;
  const { sent } = await open('/account', {
    ...ACCOUNT, 'GET /api/me/profile': () => me, 'PATCH /api/me/profile': ({ name }: { name: string }) => { me = { ...ADA, name }; return null; },
  });
  await press('Change');
  await fill(document.querySelector('[role="alertdialog"] input')!, 'Ada L.');
  await press('Change', document.querySelector('[role="alertdialog"]')!);
  expect(sent('PATCH /api/me/profile')).toEqual([{ name: 'Ada L.' }]);
  expect(words()).toContain('Ada L.');
});

it('keeps the only way to sign in, and removes one of two', async () => {
  let identities = [GOOGLE, COMPANY];
  await open('/account', {
    ...ACCOUNT, 'GET /api/me/identities': () => identities,
    'DELETE /api/me/identities/c': () => { identities = [GOOGLE]; return null; },
  });
  await press('Remove', row('Ada at work'));
  await press('Remove', document.querySelector('[role="alertdialog"]')!);
  expect(words()).not.toContain('Ada at work');
  expect(() => control('Remove', row('ada@example.test'))).toThrow();
});

it('says that an account belongs to somebody else', async () => {
  await open('/account?failed=taken', ACCOUNT);
  expect(alerts()).toEqual(['This account already belongs to another person.']);
});

it('disconnects a computer after a question', async () => {
  let computers = [STUDIO];
  await open('/account', {
    ...ACCOUNT, 'GET /api/me/computers': () => computers, 'DELETE /api/me/computers/s': () => { computers = []; return null; },
  });
  await press('Disconnect', row('studio'));
  await press('Disconnect', document.querySelector('[role="alertdialog"]')!);
  expect(words()).toContain('To connect a computer, open Settings › Organizations in Wallfacer on it, and enter http');
});

it('signs out in all browsers', async () => {
  let there = true;
  const { at } = await open('/account', {
    ...ACCOUNT, 'GET /api/me/profile': () => (there ? ADA : new Refusal(401, 'You are not signed in.')),
    'DELETE /api/me/sessions': () => { there = false; return null; },
  });
  await press('Sign out everywhere');
  expect(at()).toBe('/signin?return=/account');
});

it('connects the computer whose code it shows, in the chosen organization', async () => {
  const { sent } = await open('/connect?code=BCDF-GHJK', { 'GET /api/connect/BCDF-GHJK': { name: 'studio' }, 'POST /api/connect/BCDF-GHJK': null });
  expect(words()).toContain('BCDF-GHJK');
  expect(words()).toContain('Connect it only if you started this and the codes match');
  expect(sent('POST /api/connect/BCDF-GHJK')).toHaveLength(0);
  await press('Organization');
  await press('Chess club');
  await press('Connect');
  expect(sent('POST /api/connect/BCDF-GHJK')).toEqual([{ organization: 'chess' }]);
  expect(words()).toContain('studio is connected');
});

it('asks for the code when the address has none', async () => {
  const { at } = await open('/connect', { 'GET /api/connect/BCDF-GHJK': { name: 'studio' } });
  // The code is typed in any case, and is shown as the computer shows it.
  await fill(field('Code shown on the computer'), ' bcdf-ghjk ');
  await press('Next');
  expect(at()).toBe('/connect?code=bcdf-ghjk');
  expect(document.querySelector('samp')!.textContent).toBe('BCDF-GHJK');
  expect(words()).toContain('studio');
});

it('says when a code is over', async () => {
  await open('/connect?code=OLD', { 'GET /api/connect/OLD': new Refusal(404, 'No computer waits with this code.') });
  expect(alerts()[0]).toContain('No computer waits with this code.');
  expect(() => control('Connect')).toThrow();
});

const real = window.location;
beforeEach(() => { vi.stubGlobal('location', { origin: real.origin, href: real.href }); });
afterEach(() => { vi.stubGlobal('location', real); });

it('goes to a service to add another way to sign in', async () => {
  const { sent } = await open('/account', { ...ACCOUNT, 'POST /api/me/identities': { address: 'https://company.test/authorize?x=1' } });
  await press('Add');
  await press('Company');
  expect(sent('POST /api/me/identities')).toEqual([{ service: 'company', return: '/account' }]);
  expect(window.location.href).toBe('https://company.test/authorize?x=1');
});
