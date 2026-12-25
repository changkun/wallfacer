// GitHub is borrowed from the latere.ai account, so the tab leads to the one
// sign-in the console has, and follows it.
import { afterEach, expect, it, vi } from 'vitest';
import type { ServerConfig } from '../api/types';
import { en } from '../i18n/en';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { alerts, control, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import GithubTab from './GithubTab.vue';

const ME = { sub: 'u-1', name: 'Ada', email: 'ada@example.com' };
const CODE = {
  user_code: 'ABCD-1234', verification_uri: 'https://auth.example.com/device',
  verification_uri_complete: 'https://auth.example.com/device?user_code=ABCD-1234', expires_in: 600,
};

async function open(answers: Record<string, unknown>, options: { signedIn?: boolean; redirect?: boolean } = {}) {
  const server = serve({ 'GET /api/me': ME, 'POST /api/auth/device/start': CODE, 'POST /api/auth/device/cancel': null, ...answers });
  const pinia = stores();
  useConfigStore().server = { auth_enabled: true, auth_redirect_enabled: options.redirect ?? true } as ServerConfig;
  if (options.signedIn) await useAuthStore().fetchMe();
  await show(GithubTab, { pinia });
  return server;
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');

afterEach(() => vi.useRealTimers());

it('shows the account that is connected, and where to manage it', async () => {
  await open({ 'GET /api/github/auth/status': { connected: true, login: 'octocat', can_connect: true, manage_url: 'https://auth.example.com/me' } }, { signedIn: true });
  expect(text()).toContain('@octocat');
  expect(control('Manage at latere.ai').getAttribute('href')).toBe('https://auth.example.com/me');
});

it('leads to where GitHub is connected, and looks again when asked', async () => {
  let connected = false;
  await open({ 'GET /api/github/auth/status': () => ({ connected, login: 'octocat', can_connect: true }) }, { signedIn: true });
  expect(control('Connect at latere.ai').getAttribute('href')).toBe('https://auth.latere.ai/me');
  connected = true;
  await press('Check again');
  expect(text()).toContain('@octocat');
});

it('does not say "not connected" when the connection could not be read', async () => {
  await open({ 'GET /api/github/auth/status': new Refusal(502, 'latere.ai cannot be reached.') }, { signedIn: true });
  expect(alerts()[0]).toContain('The connection to GitHub could not be read. latere.ai cannot be reached.');
  expect(text()).not.toMatch(/not connected/i);
});

it('signs in with a code, and shows the connection of that account', async () => {
  const server = await open({
    'GET /api/auth/device/poll': { status: 'done' },
    'GET /api/github/auth/status': { connected: true, login: 'octocat', can_connect: true },
  });
  expect(server.sent('GET /api/github/auth/status')).toEqual([]);
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval'] });
  control('Sign in via latere.ai').click();
  await vi.advanceTimersByTimeAsync(50);
  expect(text()).toContain('ABCD-1234');
  await vi.advanceTimersByTimeAsync(5000);
  vi.useRealTimers();
  await settle();
  expect(text()).toContain('@octocat');
});

it('says why nobody can sign in here', async () => {
  await open({ 'POST /api/auth/device/start': new Refusal(503, 'not configured') }, { redirect: false });
  await press('Sign in via latere.ai');
  expect(text()).toContain(en['auth.redirect_unavailable']);
});
