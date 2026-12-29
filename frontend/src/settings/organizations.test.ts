// Joining an organization and leaving it, in the settings.
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { OrganizationsHere } from '../api/types';
import type { JoiningNow } from '../api/types.gen';
import { anOrganization, chess, joined } from '../../tests/organizations';
import { alerts, aWorkspace, control, field, fill, press, Refusal, serve, settle, show, stores, type Answers } from '../../tests/page';
import { useWorkspacesStore } from '../stores/workspaces';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import OrganizationsTab from './OrganizationsTab.vue';

const JOINING: JoiningNow = {
  server: 'https://team.example.com', code: 'BCDF-GHJK', page: 'https://team.example.com/connect?code=BCDF-GHJK', exposed: false, until: '2030-01-01T12:10:00Z', failure: '',
};
const ofAcme = (id: string) => ({ ...aWorkspace(id, ['/srv/app']).workspace, organization: anOrganization().id });
const Page = { components: { OrganizationsTab, ConfirmDialog, Toaster }, template: '<OrganizationsTab /><ConfirmDialog /><Toaster />' };

let now: OrganizationsHere;
beforeEach(() => { vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }); });
afterEach(() => { vi.useRealTimers(); });

async function open<Call extends string>(first: OrganizationsHere, answers?: Answers<Call>) {
  now = first;
  const server = serve({
    'GET /api/organizations': () => now, 'GET /api/workspaces': { workspaces: ['one', 'two'].map(ofAcme), folder_window: true },
    'POST /api/organizations': () => (now = { ...now, joining: JOINING }),
    'DELETE /api/organizations/joining': () => (now = joined(now.organizations)),
  }, answers);
  const pinia = stores();
  useWorkspacesStore().workspaces = ['one', 'two'].map(ofAcme);
  await show(Page, { pinia });
  return server;
}
/** The page asks again when this much time has gone by. */
async function after(ms: number) {
  vi.advanceTimersByTime(ms);
  await settle();
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');
const address = () => field('Server URL') as HTMLInputElement;
const rows = () => [...document.querySelectorAll('[aria-label="Organizations"] .row-title')].map((t) => t.textContent);

it('joins one with a code, which somebody confirms on its server', async () => {
  const server = await open(joined([]));
  expect(rows()).toEqual([]);
  await fill(address(), ' https://team.example.com ');
  await press('Join');
  expect(server.sent('POST /api/organizations')).toEqual([{ server: 'https://team.example.com' }]);
  expect(text()).toContain('BCDF-GHJK');
  expect(text(), 'the server names the computer beside the code').toContain('confirm this code for laptop.');
  expect(text()).not.toContain('others on the network');
  expect(control(/^Open page/).getAttribute('href')).toBe(JOINING.page);

  now = joined();
  await after(2000);
  expect(rows()).toEqual(['Acme', 'Sync boards, rules and comments']);
  expect(text()).toContain('team.example.com · Ada · 2 workspaces');
  expect(text()).toContain('Join another organization');
  // What was there is now of the first one.
  expect(server.calls.filter((c) => c.call === 'GET /api/workspaces')).toHaveLength(1);
});

it('warns of a server to which everybody on the way can listen', async () => {
  await open(joined([], { joining: { ...JOINING, exposed: true } }));
  expect(text()).toContain('others on the network can read the traffic');
});

it('says why it cannot join, and keeps the address', async () => {
  await open(joined([]), { 'POST /api/organizations': new Refusal(502, 'The server does not answer.') });
  await fill(address(), 'https://team.example.com');
  await press('Join');
  expect(alerts()).toEqual(['The organization was not joined. The server does not answer.']);
  expect(address().value).toBe('https://team.example.com');
});

it('has the address for another try when nobody has confirmed the code, or the person gives up', async () => {
  await open(joined([], { joining: JOINING }));
  now = joined([], { joining: { ...JOINING, failure: 'The code has expired.' } });
  await after(2000);
  expect(alerts()).toEqual(['The code has expired.']);
  expect(address().value).toBe('https://team.example.com');
  await press('Join');
  expect(text()).toContain('BCDF-GHJK');
  await press('Cancel');
  expect(text()).not.toContain('BCDF-GHJK');
  expect(address().value).toBe('https://team.example.com');
});

it('leaves one, after it has said what that means', async () => {
  const server = await open(joined([anOrganization(), chess()]), { 'DELETE /api/organizations/{organization}': () => { now = joined([chess()]); return { told: false }; } });
  await press('Leave Acme');
  expect(text()).toContain('The workspaces stay here, without the team');
  await press('Cancel', document.querySelector('[role="alertdialog"]')!);
  expect(rows()).toContain('Acme');
  await press('Leave Acme');
  await press('Leave', document.querySelector('[role="alertdialog"]')!);
  expect(server.sent(`DELETE /api/organizations/${encodeURIComponent(anOrganization().id)}`)).toHaveLength(1);
  expect(rows()).toEqual(['Chess club', 'Sync boards, rules and comments']);
  expect(text()).toContain('the server could not be reached');
});

it('says what is wrong with a connection, and is up to date by itself', async () => {
  await open(joined([anOrganization({ state: 'connecting' }), chess({ state: 'refused' })]));
  expect(text()).toContain('Connecting…');
  expect(text()).toContain('This computer was removed on the server');
  now = joined([anOrganization(), chess({ state: 'refused' })]);
  await after(2000); // a connection comes soon after the joining, and is waited for
  expect(text()).not.toContain('Connecting…');
  now = joined([anOrganization(), chess()]);
  await after(5000);
  expect(text()).not.toContain('was removed on the server');
});

it('is connected to all of them or to none', async () => {
  const server = await open(joined(), { 'PUT /api/organizations': (body: { on: boolean }) => (now = joined([anOrganization({ state: body.on ? 'connected' : 'off' })], body)) });
  await press('Sync boards, rules and comments');
  expect(server.sent('PUT /api/organizations')).toEqual([{ on: false }]);
  expect(control('Sync boards, rules and comments').getAttribute('aria-checked')).toBe('false');
});

it('shares comments over the server that Wallfacer was started with, or does not', async () => {
  await open(joined([], { comments: 'connected' }), { 'PUT /api/organizations': (body: object) => (now = joined([], { ...body, comments: 'off' })) });
  await press('Share comments on specs');
  expect(control('Share comments on specs').getAttribute('aria-checked')).toBe('false');
});

it('says when they cannot be loaded', async () => {
  await open(joined([]), { 'GET /api/organizations': new Refusal(500, 'broken') });
  expect(alerts().join()).toContain('The organizations could not be loaded. broken');
});
