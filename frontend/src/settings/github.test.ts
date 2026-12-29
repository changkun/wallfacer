import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { GitHubConnection } from '../api/types';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textsIn, type Answers } from '../../tests/page';
import GithubTab from './GithubTab.vue';

const NOBODY: GitHubConnection = {
  available: true, login: '', ended: false, code: null, app: { url: '', client_id: 'Iv1.a', name: 'wallfacer' },
  repositories_url: 'https://github.com/apps/wallfacer/installations/new', forget_url: 'https://github.com/settings/apps/authorizations',
};
const OCTO = { ...NOBODY, login: 'octocat' };
const WAITING = { ...NOBODY, code: { code: 'ABCD-1234', url: 'https://github.com/login/device', expires_at: new Date(Date.now() + 9e5).toISOString() } };

async function open<Call extends string>(first: GitHubConnection | Refusal, answers?: Answers<Call>) {
  const github = { is: first };
  const server = serve({
    'GET /api/github': () => github.is,
    'POST /api/github/connect': () => (github.is = WAITING),
    'DELETE /api/github': () => { github.is = NOBODY; },
  }, answers);
  await show(GithubTab, { pinia: stores() });
  return { server, github };
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');

beforeEach(() => vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'], shouldAdvanceTime: true }));
afterEach(() => vi.useRealTimers());
async function later() {
  await vi.advanceTimersByTimeAsync(2100);
  await settle();
}

it('shows a code, and the account once the person has entered it', async () => {
  const { server, github } = await open(NOBODY);
  await press('Connect');
  expect(text()).toContain('ABCD-1234');
  expect(control(/Open GitHub/).getAttribute('href')).toBe('https://github.com/login/device');
  await later();
  expect(text()).toContain('ABCD-1234');
  github.is = OCTO;
  await later();
  expect(text()).toContain('@octocat');
  const asked = server.sent('GET /api/github').length;
  await later();
  expect(server.sent('GET /api/github').length).toBe(asked);
});

it('says so when the code was not entered', async () => {
  const { github } = await open(WAITING);
  github.is = NOBODY;
  await later();
  expect(text()).toContain('expired or was rejected');
  await press('Connect');
  expect(text()).toContain('ABCD-1234');
});

it('asks again after a question that failed', async () => {
  const { github } = await open(WAITING);
  github.is = new Refusal(502, 'GitHub cannot be reached.');
  await later();
  expect(text()).toContain('ABCD-1234');
  github.is = OCTO;
  await later();
  expect(text()).toContain('@octocat');
});

it('stops waiting for a code without a word about it', async () => {
  await open(WAITING);
  await press('Cancel');
  expect(text()).not.toContain('ABCD-1234');
  expect(text()).not.toContain('expired or was rejected');
});

it('leads to the repositories, and after disconnecting to where GitHub forgets the app', async () => {
  await open(OCTO);
  expect(control(/Choose repositories/).getAttribute('href')).toBe(NOBODY.repositories_url);
  await press('Disconnect');
  expect(text()).not.toContain('@octocat');
  expect(control('remove the app on GitHub').getAttribute('href')).toBe(NOBODY.forget_url);
});

it('says that a connection has ended, and connects again', async () => {
  await open({ ...OCTO, ended: true });
  expect(text()).toContain('Expired');
  await press('Reconnect');
  expect(text()).toContain('ABCD-1234');
});

it('says why there is no code', async () => {
  await open(NOBODY, { 'POST /api/github/connect': new Refusal(409, 'GitHub gives no code for this app.') });
  await press('Connect');
  expect(alerts()).toEqual(['GitHub was not connected. GitHub gives no code for this app.']);
});

it('does not say "not connected" when the connection could not be read', async () => {
  await open(new Refusal(500, 'The keyring is locked.'));
  expect(alerts()[0]).toContain('The GitHub connection could not be loaded. The keyring is locked.');
  expect(text()).not.toMatch(/not connected/i);
});

it('names one way to connect while there is no app', async () => {
  const { server } = await open({ ...NOBODY, available: false, app: { url: '', client_id: '', name: 'wallfacer' } }, {
    'PUT /api/github/app': { ...NOBODY, app: { url: '', client_id: 'Iv1.b', name: 'my-wallfacer' } },
  });
  // Nothing says what cannot be done yet.
  expect([...document.querySelectorAll('section.card')].map((c) => c.getAttribute('aria-label'))).toEqual(['GitHub app']);
  expect(text()).not.toMatch(/not connected|first/i);
  expect([...document.querySelectorAll('a')].map((a) => a.textContent!.trim())).toEqual(['Create a GitHub app with device flow']);
  await fill(field('Client ID'), 'Iv1.b');
  await press('Save');
  expect(server.sent('PUT /api/github/app')).toHaveLength(1);
  expect(text()).toContain('Not connected');
  await press('Connect');
  expect(text()).toContain('ABCD-1234');
});

it('shows an account that was connected through an app that is gone', async () => {
  await open({ ...OCTO, available: false, ended: true, app: { url: '', client_id: '', name: 'wallfacer' } });
  expect(text()).toContain('@octocat');
  expect(text()).toContain('Expired');
  expect(text()).not.toContain('Reconnect');
});

it('takes an app of a team, and keeps what was typed when it is refused', async () => {
  const mine = { ...NOBODY, app: { url: 'https://git.example.com', client_id: 'Iv1.b', name: '' } };
  const put: { is: GitHubConnection | Refusal } = { is: new Refusal(400, 'The address is wrong.') };
  const { server } = await open({ ...NOBODY, available: false, app: { url: '', client_id: '', name: 'wallfacer' } }, { 'PUT /api/github/app': () => put.is });
  expect([...document.querySelectorAll('label.row')].map(textsIn)).toEqual(['Client ID Create a GitHub app with device flow', 'App name in its URL', 'GitHub Enterprise Server']);
  expect(field('GitHub Enterprise Server').getAttribute('placeholder'), 'the one that is used when none is entered').toBe('https://github.com');
  expect(document.querySelector('footer')).toBeNull();
  await fill(field('Client ID'), 'Iv1.b');
  await fill(field('App name in its URL'), '');
  await fill(field('GitHub Enterprise Server'), 'https://git.example.com');
  expect(control(/Create a GitHub app/).getAttribute('href')).toMatch(/^https:\/\/git\.example\.com\/settings\/apps\/new\?.*issues=read&pull_requests=write/);
  await press('Save');
  expect(alerts()).toEqual(['The app was not saved. The address is wrong.']);
  expect((field('Client ID') as HTMLInputElement).value).toBe('Iv1.b');
  put.is = mine;
  await press('Save');
  expect(server.sent('PUT /api/github/app').at(-1)).toEqual(mine.app);
  expect(control('Connect')).toBeTruthy();
  expect(document.querySelector('footer')).toBeNull();
});
