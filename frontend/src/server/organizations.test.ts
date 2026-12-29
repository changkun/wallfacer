// The organizations of a person: going from one to another, the members, and
// how others get in.
import { expect, it } from 'vitest';
import type { Invitation, OrganizationMember, Profile } from '../api/types';
import { alerts, control, field, fill, press, Refusal, settle, textIn } from '../../tests/page';
import { ADA, open, words } from '../../tests/server';

const MEMBERS: OrganizationMember[] = [
  { id: 'ada', name: 'Ada', email: 'ada@example.test', role: 'owner', since: '2026-12-01T10:00:00Z' },
  { id: 'bo', name: 'Bo', role: 'member', since: '2026-12-02T10:00:00Z' },
];
const LINK = 'https://wallfacer.test/invite/SECRET';
const INVITATION: Invitation = { id: 'i1', organization: 'Acme', by: 'Ada', created: '2026-12-20T10:00:00Z', ends: '2026-12-27T10:00:00Z' };

it('opens the organization that was open last', async () => {
  expect((await open('/')).at()).toBe('/o/acme');
});

it('goes to another organization from the menu', async () => {
  const { at, sent } = await open('/o/acme', { 'PUT /api/me/organization': null });
  await press('Ada', document.querySelector('header')!);
  expect(control('Acme', document.querySelector('[role="menu"]')!).getAttribute('aria-checked')).toBe('true');
  await press('Chess club');
  expect(sent('PUT /api/me/organization')).toEqual([{ organization: 'chess' }]);
  expect(at()).toBe('/o/chess');
  expect(document.querySelector('h1')!.textContent).toBe('Chess club');
});

it('makes a new organization for somebody who is in none', async () => {
  let me: Profile = { ...ADA, organizations: [], open: '' };
  const { at, sent } = await open('/', {
    'GET /api/me/profile': () => me,
    'POST /api/o': () => {
      const place = { slug: 'choir', name: 'Choir', role: 'owner' as const };
      me = { ...ADA, organizations: [place], open: 'choir' };
      return place;
    },
    'GET /api/o/choir/members': [], 'GET /api/o/choir/invitations': [],
  });
  expect(words()).toContain('You are in no organization');
  await press('New organization…');
  await fill(document.querySelector('[role="alertdialog"] input')!, 'Choir');
  await press('Create');
  expect(sent('POST /api/o')).toEqual([{ name: 'Choir' }]);
  expect(at()).toBe('/o/choir');
});

it('says that there is no page for an organization one is not in', async () => {
  await open('/o/other');
  expect(words()).toContain('This organization does not exist, or you have no access to it.');
});

it('shows the letter of somebody whose picture cannot be had', async () => {
  await open('/o/acme?tab=members', { 'GET /api/o/acme/members': [MEMBERS[0], { ...MEMBERS[1], picture: 'https://pictures.test/bo' }] });
  const picture = document.querySelector('img[src="https://pictures.test/bo"]')!;
  const mark = picture.parentElement!;
  picture.dispatchEvent(new Event('error'));
  await settle();
  expect(mark.querySelector('img')).toBeNull();
  expect(mark.textContent).toBe('B');
});

it('lets an owner give a member another role', async () => {
  let members = MEMBERS;
  const { sent } = await open('/o/acme?tab=members', {
    'GET /api/o/acme/members': () => members,
    'PATCH /api/o/acme/members/bo': ({ role }: { role: 'owner' }) => { members = [MEMBERS[0], { ...MEMBERS[1], role }]; return null; },
  });
  expect(words()).toContain('BoMember');
  await press('Actions for Bo');
  await press(/^Make an owner/);
  expect(sent('PATCH /api/o/acme/members/bo')).toEqual([{ role: 'owner' }]);
  expect(words()).toContain('BoOwner');
});

it('removes a member after a question', async () => {
  let members = MEMBERS;
  const { sent } = await open('/o/acme?tab=members', {
    'GET /api/o/acme/members': () => members,
    'DELETE /api/o/acme/members/bo': () => { members = [MEMBERS[0]]; return null; },
  });
  const ask = async (answer: string) => {
    await press('Actions for Bo');
    await press('Remove…');
    await press(answer);
  };
  await ask('Cancel');
  expect(sent('DELETE /api/o/acme/members/bo')).toHaveLength(0);
  await ask('Remove');
  expect(sent('DELETE /api/o/acme/members/bo')).toHaveLength(1);
  expect(words()).not.toContain('BoMember');
});

it('shows the sentence of the server when the last owner wants to leave', async () => {
  const { at } = await open('/o/acme?tab=members', {
    'GET /api/o/acme/members': MEMBERS,
    'DELETE /api/o/acme/members/ada': new Refusal(409, 'An organization needs an owner. Make somebody else an owner first.'),
  });
  await press('Actions for Ada');
  await press('Leave…');
  await press('Leave');
  expect(words()).toContain('Make somebody else an owner first.');
  expect(at()).toBe('/o/acme?tab=members');
});

it('lets a member leave, and nothing else', async () => {
  let me: Profile = { ...ADA, open: 'chess' };
  let answered = Promise.resolve();
  const { at } = await open('/o/chess?tab=members', {
    'GET /api/me/profile': () => answered.then(() => me),
    'GET /api/o/chess/members': [{ ...MEMBERS[0], role: 'member' }, { ...MEMBERS[1], role: 'owner' }],
    'DELETE /api/o/chess/members/ada': () => { me = { ...ADA, organizations: [ADA.organizations![0]], open: 'acme' }; return null; },
  });
  expect(words()).not.toContain('Invitations');
  expect(words()).not.toContain('Rename');
  expect(() => control('Actions for Bo')).toThrow();
  await press('Actions for Ada');
  expect([...document.querySelectorAll('[role="menuitem"]')].map((i) => i.textContent!.trim())).toEqual(['Leave…']);
  await press('Leave…');
  // The server takes longer than the browser to go from one page to another.
  let answer = () => {};
  answered = new Promise((done) => { answer = done; });
  await press('Leave');
  answer();
  await settle();
  expect(at()).toBe('/o/acme');
});

it('renames the organization', async () => {
  let me = ADA;
  const { sent } = await open('/o/acme', {
    'GET /api/me/profile': () => me,
    'PATCH /api/o/acme': ({ name }: { name: string }) => { me = { ...ADA, organizations: [{ slug: 'acme', name, role: 'owner' }] }; return null; },
  });
  await press('More for Acme');
  await press('Rename');
  await fill(document.querySelector('[role="alertdialog"] input')!, 'Acme Labs');
  await press('Rename', document.querySelector('[role="alertdialog"]')!);
  expect(sent('PATCH /api/o/acme')).toEqual([{ name: 'Acme Labs' }]);
  expect(document.querySelector('h1')!.textContent).toBe('Acme Labs');
});

it('shows the link of an invitation when it is made, and until it is withdrawn', async () => {
  let open_: Invitation[] = [];
  await open('/o/acme?tab=members', {
    'GET /api/o/acme/invitations': () => open_,
    'POST /api/o/acme/invitations': () => { open_ = [INVITATION]; return { ...INVITATION, link: LINK }; },
    'DELETE /api/o/acme/invitations/i1': () => { open_ = []; return null; },
  });
  expect(words()).toContain('Nobody is invited.');
  await press('New link');
  expect(textIn(field('Link of the invitation'))).toBe(LINK);
  expect(words()).toContain('Link by Ada');
  await press('Withdraw');
  expect(() => field('Link of the invitation')).toThrow();
  expect(words()).toContain('Nobody is invited.');
});

it('opens an invitation and joins', async () => {
  let me: Profile = { ...ADA, organizations: [] };
  const { at, sent } = await open('/invite/SECRET', {
    'GET /api/me/profile': () => me,
    'GET /api/invitations/SECRET': INVITATION,
    'POST /api/invitations/SECRET': () => { me = ADA; return { organization: 'acme' }; },
  });
  expect(words()).toContain('Ada invites you to the organization Acme.');
  expect(sent('POST /api/invitations/SECRET')).toHaveLength(0);
  await press('Join as Ada');
  expect(at()).toBe('/o/acme');
});

it('says when an invitation is over', async () => {
  await open('/invite/OLD', { 'GET /api/invitations/OLD': new Refusal(404, 'This invitation was used, withdrawn or is older than seven days.') });
  expect(alerts()[0]).toContain('This invitation was used, withdrawn or is older than seven days.');
  expect(() => control('Join as Ada')).toThrow();
});
