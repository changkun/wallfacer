import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ServerConfig } from '../api/types';
import type { DeviceSignInProgress } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { usePrefsStore } from '../stores/prefs';
import { useUiStore } from '../stores/ui';
import { useToastStore } from '../ui/toast';
import { control, press, Refusal, serve, settle, show, stores, type Answers } from '../../tests/page';
import AccountMenu from './AccountMenu.vue';
import { useAccount } from './useAccount';

const NO_REDIRECT = 'Sign-in cannot return to this page, because Wallfacer is not running on its usual port. Run “wallfacer auth login” in a terminal, or restart Wallfacer on that port.';
const ada = { sub: 'u1', email: 'ada@example.com', name: 'Ada Lovelace', avatar_url: '', initials: 'AL' };
const START = 'POST /api/auth/device/start';
const POLL = 'GET /api/auth/device/poll';
const code = { user_code: 'ABCD-1234', verification_uri: 'https://auth.example/device', verification_uri_complete: 'https://auth.example/device?c=1', expires_in: 600 };
const noCode = new Refusal(409, 'The sign-in service does not support signing in with a code here.', 'sign_in_code_unavailable');

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

/** The frame asks who is signed in. */
const Frame = { components: { AccountMenu }, setup: useAccount, template: '<AccountMenu :collapsed="false" />' };
async function menu<Call extends string>(config: Partial<ServerConfig>, answers?: Answers<Call>, at = '/board') {
  useConfigStore().server = { auth_enabled: true, auth_redirect_enabled: true, ...config } as ServerConfig;
  const server = serve({ 'GET /api/me': new Refusal(401, 'not signed in'), 'GET /stats': { total_cost_usd: 6.871 } }, answers);
  const page = await show(Frame, { pinia, at });
  return { server, ...page };
}
const button = () => document.querySelector<HTMLElement>('.account-button')!;
const panel = () => document.querySelector<HTMLElement>('[role="dialog"]');
/** The address the browser is sent to, '' while it stays. */
let sentTo: { href: string };
beforeEach(() => {
  sentTo = { href: '' };
  vi.stubGlobal('location', sentTo);
});
const dialogError = () => document.querySelector('.device-error')?.textContent ?? '';

describe('the menu at the foot of the rail', () => {
  it('leads to the docs, and closes', async () => {
    const { router } = await menu({});
    await press('Account and docs. Not signed in');
    await press('Docs', panel()!);
    expect(router.currentRoute.value.path).toBe('/docs');
    expect(panel()).toBeNull();
  });

  it('opens the list of the shortcuts, with the key for it', async () => {
    await menu({});
    await press(/^Account and docs/);
    expect(control(/^Shortcuts/, panel()!).querySelector('kbd')!.textContent).toBe('?');
    await press(/^Shortcuts/, panel()!);
    expect([useUiStore().showShortcuts, panel()]).toEqual([true, null]);
  });

  it('leads to Usage, with what the workspace spent lately', async () => {
    const { server, router } = await menu({ agent_session_window_days: 30 }, {}, '/settings?tab=models');
    expect(server.calls.some((c) => c.call === 'GET /stats'), 'asked for only when the menu opens').toBe(false);
    await press(/^Account and docs/);
    expect([...panel()!.querySelectorAll('a')].map((a) => a.dataset.nav)).toEqual(['analytics', 'docs']);
    expect(server.calls.find((c) => c.call === 'GET /stats')?.query.days).toBe('30');
    expect(control(/^Usage/, panel()!).textContent).toContain('$6.87 in 30 days');
    await press(/^Usage/, panel()!);
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=analytics');
    await press(/^Account and docs/);
    expect([...panel()!.querySelectorAll<HTMLElement>('[aria-current="page"]')].map((a) => a.dataset.nav)).toEqual(['analytics']);
  });

  it('leads to Usage also when the costs are not known', async () => {
    await menu({}, { 'GET /stats': new Refusal(500, 'The data folder cannot be read.') });
    await press(/^Account and docs/);
    expect(control('Usage', panel()!)).toBeTruthy();
    expect(useToastStore().toasts).toEqual([]);
  });

  it('is there without a sign-in, and offers none', async () => {
    const { server } = await menu({ auth_enabled: false });
    await press('Account and docs. Personal');
    expect(control('Docs', panel()!)).toBeTruthy();
    expect(panel()!.textContent).not.toMatch(/sign/i);
    expect(server.calls.map((c) => c.call), 'nobody is asked for').toEqual(['GET /stats']);
  });

  it('is marked while one of its pages is on screen', async () => {
    await menu({}, {}, '/docs/guide/usage');
    expect(button().classList.contains('is-here')).toBe(true);
    await press(/^Account and docs/);
    expect(panel()!.querySelector('[aria-current="page"]')?.getAttribute('data-nav')).toBe('docs');
  });

  it('sets the theme and stays open', async () => {
    await menu({});
    await press(/^Account and docs/);
    await press('Dark', panel()!);
    expect(usePrefsStore().theme).toBe('dark');
    expect(control('Dark', panel()!).getAttribute('aria-pressed')).toBe('true');
  });

  it('closes on Escape and gives the focus back', async () => {
    await menu({});
    button().focus();
    await press(/^Account and docs/);
    expect(panel()!.contains(document.activeElement)).toBe(true);
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await new Promise((r) => { setTimeout(r, 0); });
    expect(panel()).toBeNull();
    expect(document.activeElement).toBe(button());
  });
});

describe('a newer version in the menu', () => {
  const newer = { version: '0.9.0', page: 'https://github.com/changkun/wallfacer/releases/tag/v0.9.0' };
  const mark = () => button().querySelector('[title="0.9.0 is available"]');

  it('has a mark on the closed button and one row that leads to it', async () => {
    const { router } = await menu({ newer });
    expect(mark()).not.toBeNull();
    await press('Account and docs. Not signed in. 0.9.0 is available');
    await press(/^Update/, panel()!);
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=about');
    expect(panel()).toBeNull();
    expect(useToastStore().toasts).toEqual([]);
  });

  it('has no mark of the open page, which is among the settings', async () => {
    await menu({ newer }, {}, '/settings?tab=about');
    await press(/^Account and docs/);
    expect([...panel()!.querySelectorAll('[aria-current]')].map((a) => a.getAttribute('data-nav'))).toEqual([]);
  });

  it('is not there without one', async () => {
    await menu({});
    expect(button().querySelector('.page-sign')).toBeNull();
    await press('Account and docs. Not signed in');
    expect(panel()!.textContent).not.toContain('Update');
  });

  it('comes when the server found it meanwhile, and goes after the update', async () => {
    let now: Partial<ServerConfig> = { newer };
    await menu({}, { 'GET /api/config': () => now });
    expect(mark()).toBeNull();
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(mark()).not.toBeNull();
    now = {};
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(mark()).toBeNull();
  });

  it('is on the folded rail too, where the button has only its icon', async () => {
    useConfigStore().server = { newer } as ServerConfig;
    serve({});
    await show(AccountMenu, { pinia, props: { collapsed: true } });
    expect(mark()).not.toBeNull();
    expect(button().getAttribute('aria-label')).toBe('Account and docs. Personal. 0.9.0 is available');
  });
});

it('has the settings in the menu on the folded rail, which has no gear', async () => {
  serve({ 'GET /stats': { total_cost_usd: 6.871 } });
  const { router } = await show(AccountMenu, { pinia, at: '/board', props: { collapsed: true } });
  await press('Account and docs. Personal');
  await press(/^Settings/, panel()!);
  expect([router.currentRoute.value.path, panel()]).toEqual(['/settings', null]);
  expect(document.querySelector('.account-button')!.classList.contains('is-here')).toBe(true);
});

describe('the account in the menu', () => {
  it('names who is signed in, and signs them out', async () => {
    const { server } = await menu({}, { 'GET /api/me': ada, 'POST /logout': { redirect: 'https://auth.example/logout?post_logout_redirect_uri=x' } });
    await press('Ada Lovelace. ada@example.com');
    expect(panel()!.textContent).toContain('ada@example.com');
    await press('Sign out', panel()!);
    expect(server.sent('POST /logout')).toHaveLength(1);
    expect(sentTo.href).toBe('https://auth.example/logout?post_logout_redirect_uri=x');
    expect(panel()).toBeNull();
  });

  it('says so when they are still signed in', async () => {
    await menu({}, { 'GET /api/me': ada, 'POST /logout': new Refusal(500, 'The server failed.') });
    await press('Ada Lovelace. ada@example.com');
    await press('Sign out', panel()!);
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['You were not signed out. The server failed.']);
    expect(sentTo.href).toBe('');
  });

  it('is there once somebody has signed in with a command, and comes back to the page', async () => {
    let answer: typeof ada | null = null;
    await menu({}, { 'GET /api/me': () => answer });
    expect(button().getAttribute('aria-label')).toBe('Account and docs. Not signed in');
    answer = ada;
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(button().getAttribute('aria-label')).toBe('Ada Lovelace. ada@example.com');
  });

  describe('signs in with a code', () => {
    beforeEach(() => { vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }); });
    afterEach(() => { vi.useRealTimers(); });
    /** The page asks again how far the sign-in is. */
    const asksAgain = async () => {
      vi.advanceTimersByTime(2000);
      await settle();
    };

    it('on every port', async () => {
      let how: DeviceSignInProgress = { status: 'pending' };
      let answer: typeof ada | null = null;
      await menu({ auth_redirect_enabled: false }, { 'GET /api/me': () => answer, [START]: code, [POLL]: () => how });
      await press(/^Account and docs/);
      await press('Sign in', panel()!);
      expect(document.querySelector('.device-code')?.textContent).toContain('ABCD-1234');
      expect(button().getAttribute('aria-expanded'), 'the menu made room for the code').toBe('false');
      await asksAgain();
      expect(document.querySelector('.device-code')).not.toBeNull();
      [how, answer] = [{ status: 'done' }, ada];
      await asksAgain();
      expect(button().getAttribute('aria-label')).toBe('Ada Lovelace. ada@example.com');
    });

    it('and tries again when the code was not confirmed in time', async () => {
      const { server } = await menu({}, { [START]: code, [POLL]: { status: 'expired', error: 'The code expired. Try again.' }, 'POST /api/auth/device/cancel': null });
      await press(/^Account and docs/);
      await press('Sign in', panel()!);
      await asksAgain();
      expect(dialogError()).toBe('The code expired. Try again.');
      await press('Retry');
      expect(server.sent(START)).toHaveLength(2);
      await press('Cancel');
      expect(document.querySelector('.device-code')).toBeNull();
    });
  });

  it('says why the server gives no code', async () => {
    await menu({}, { [START]: new Refusal(409, 'Sign in on the computer that runs Wallfacer.', 'sign_in_at_computer') });
    await press(/^Account and docs/);
    await press('Sign in', panel()!);
    expect([dialogError(), sentTo.href]).toEqual(['Sign in on the computer that runs Wallfacer.', '']);
  });

  it('goes to the page of the sign-in where there are no codes', async () => {
    await menu({}, { [START]: noCode });
    await press(/^Account and docs/);
    await press('Sign in', panel()!);
    expect(sentTo.href).toBe('/login?return_to=%2F');
  });

  it('says why when neither way works', async () => {
    await menu({ auth_redirect_enabled: false }, { [START]: noCode });
    await press(/^Account and docs/);
    await press('Sign in', panel()!);
    expect(sentTo.href).toBe('');
    expect(dialogError()).toContain(NO_REDIRECT);
  });
});
