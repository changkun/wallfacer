import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ServerConfig } from '../api/types';
import { en } from '../i18n/en';
import { useConfigStore } from '../stores/config';
import { usePrefsStore } from '../stores/prefs';
import { useToastStore } from '../ui/toast';
import { Refusal, control, press, serve, settle, show, stores } from '../../tests/page';
import AccountMenu from './AccountMenu.vue';

const ada = {
  sub: 'u1', principal_id: 'u1', email: 'ada@example.com', name: 'Ada Lovelace', avatar_url: '', initials: 'AL', org_id: '', org_name: '', roles: [],
  orgs: [{ id: 'studio', name: 'Design Studio', owner: true }],
};
const SWITCH = 'POST /api/me/switch-org';
const noCode = new Refusal(503, 'device-code auth not configured');

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

async function menu(config: Partial<ServerConfig>, answers: Record<string, unknown> = {}, at = '/board') {
  useConfigStore().server = { auth_enabled: true, auth_redirect_enabled: true, ...config } as ServerConfig;
  const server = serve({ 'GET /api/me': new Refusal(401, 'not signed in'), 'GET /stats': { total_cost_usd: 6.871 }, ...answers });
  const page = await show(AccountMenu, { pinia, props: { collapsed: false }, at });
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
  it('leads to the settings and the docs, and closes', async () => {
    const { router } = await menu({});
    await press('Settings and docs. Not signed in');
    expect(control(/^Settings/, panel()!).getAttribute('href')).toBe('/settings');
    await press('Docs', panel()!);
    expect(router.currentRoute.value.path).toBe('/docs');
    expect(panel()).toBeNull();
  });

  it('leads to Analytics, with what the workspace spent lately', async () => {
    const { server, router } = await menu({ agent_session_window_days: 30 }, {}, '/settings?tab=models');
    expect(server.calls.some((c) => c.call === 'GET /stats'), 'asked for only when the menu opens').toBe(false);
    await press(/^Settings and docs/);
    expect([...panel()!.querySelectorAll('a')].map((a) => a.dataset.nav)).toEqual(['settings', 'analytics', 'docs']);
    expect(server.calls.find((c) => c.call === 'GET /stats')?.query.days).toBe('30');
    expect(control(/^Analytics/, panel()!).textContent).toContain('$6.87 in 30 days');
    await press(/^Analytics/, panel()!);
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=analytics');
    await press(/^Settings and docs/);
    expect([...panel()!.querySelectorAll<HTMLElement>('[aria-current="page"]')].map((a) => a.dataset.nav)).toEqual(['analytics']);
  });

  it('leads to Analytics also when the costs are not known', async () => {
    await menu({}, { 'GET /stats': new Refusal(500, 'The data folder cannot be read.') });
    await press(/^Settings and docs/);
    expect(control('Analytics', panel()!)).toBeTruthy();
    expect(useToastStore().toasts).toEqual([]);
  });

  it('is there without a sign-in, and offers none', async () => {
    const { server } = await menu({ auth_enabled: false });
    await press('Settings and docs');
    expect(control(/^Settings/, panel()!)).toBeTruthy();
    expect(panel()!.textContent).not.toMatch(/sign/i);
    expect(server.calls.map((c) => c.call), 'nobody is asked for').toEqual(['GET /stats']);
  });

  it('is marked while one of its pages is on screen', async () => {
    await menu({}, {}, '/docs/guide/usage');
    expect(button().classList.contains('is-here')).toBe(true);
    await press(/^Settings and docs/);
    expect(panel()!.querySelector('[aria-current="page"]')?.getAttribute('data-nav')).toBe('docs');
  });

  it('sets the theme and stays open', async () => {
    await menu({});
    await press(/^Settings and docs/);
    await press('Dark', panel()!);
    expect(usePrefsStore().theme).toBe('dark');
    expect(control('Dark', panel()!).getAttribute('aria-pressed')).toBe('true');
  });

  it('closes on Escape and gives the focus back', async () => {
    await menu({});
    button().focus();
    await press(/^Settings and docs/);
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
    await press('Settings and docs. Not signed in. 0.9.0 is available');
    await press('Update to 0.9.0', panel()!);
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=about');
    expect(panel()).toBeNull();
    expect(useToastStore().toasts).toEqual([]);
  });

  it('leaves the mark of the open page to Settings', async () => {
    await menu({ newer }, {}, '/settings?tab=about');
    await press(/^Settings and docs/);
    expect([...panel()!.querySelectorAll('[aria-current]')].map((a) => a.getAttribute('data-nav'))).toEqual(['settings']);
  });

  it('is not there without one', async () => {
    await menu({});
    expect(button().querySelector('.nav-dot')).toBeNull();
    await press('Settings and docs. Not signed in');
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
    expect(button().getAttribute('aria-label')).toBe('Settings and docs. 0.9.0 is available');
  });
});

describe('the account in the menu', () => {
  it('names who is signed in, and signs them out', async () => {
    await menu({}, { 'GET /api/me': ada });
    await press('Ada Lovelace. Personal');
    expect(panel()!.textContent).toContain('ada@example.com');
    await press('Sign out', panel()!);
    expect(sentTo.href).toBe('/logout');
    expect(panel()).toBeNull();
  });

  it('goes over to an organization once, and not to the one that is open', async () => {
    const { server } = await menu({}, { 'GET /api/me': ada, [SWITCH]: { redirect: '/login?org_id=studio&return_to=%2F' } });
    await press(/^Ada Lovelace/);
    expect(control('Personal', panel()!).getAttribute('aria-pressed')).toBe('true');
    await press('Personal', panel()!);
    expect(server.sent(SWITCH)).toEqual([]);
    await press(/^Design Studio/, panel()!);
    expect(server.sent(SWITCH)).toEqual([{ org_id: 'studio' }]);
    expect(sentTo.href).toBe('/login?org_id=studio&return_to=%2F');
    expect((control('Personal', panel()!) as HTMLButtonElement).disabled).toBe(true);
  });

  it('goes back to the personal account', async () => {
    const { server } = await menu({}, { 'GET /api/me': { ...ada, org_id: 'studio', org_name: 'Design Studio' }, [SWITCH]: { redirect: '/login?org_id=&return_to=%2F' } });
    await press('Ada Lovelace. Design Studio');
    await press('Personal', panel()!);
    expect(server.sent(SWITCH)).toEqual([{ org_id: '' }]);
    expect(sentTo.href).toBe('/login?org_id=&return_to=%2F');
  });

  it('stays and says why when the server does not make the change', async () => {
    const answers: Record<string, unknown> = { 'GET /api/me': ada, [SWITCH]: new Refusal(502, 'The sign-in service did not answer.') };
    const { server } = await menu({}, answers);
    await press(/^Ada Lovelace/);
    await press(/^Design Studio/, panel()!);
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The organization was not changed. The sign-in service did not answer.']);
    expect(sentTo.href).toBe('');
    expect(control(/^Design Studio/, panel()!).textContent).not.toContain('Opening');
    await press(/^Design Studio/, panel()!);
    expect(server.sent(SWITCH), 'it can be tried again').toHaveLength(2);
  });

  it('signs in for the organization once the session has ended', async () => {
    await menu({}, { 'GET /api/me': { ...ada, orgs: [{ id: 'a&b', name: 'Design Studio' }] }, [SWITCH]: new Refusal(401, 'Sign in to do this.') });
    await press(/^Ada Lovelace/);
    await press(/^Design Studio/, panel()!);
    expect(sentTo.href).toBe('/login?org_id=a%26b');
    expect(useToastStore().toasts).toEqual([]);
  });

  it('says why where the server cannot go to the page of the sign-in', async () => {
    const { server } = await menu({ auth_redirect_enabled: false }, { 'GET /api/me': ada });
    await press(/^Ada Lovelace/);
    await press(/^Design Studio/, panel()!);
    expect(server.sent(SWITCH)).toEqual([]);
    expect(sentTo.href).toBe('');
    expect(dialogError()).toContain(en['auth.redirect_unavailable']);
  });

  it('signs in with a code', async () => {
    const start = { user_code: 'ABCD-1234', verification_uri: 'https://auth.example/device', verification_uri_complete: 'https://auth.example/device?c=1', expires_in: 600 };
    await menu({ auth_redirect_enabled: false }, { 'POST /api/auth/device/start': start, 'POST /api/auth/device/cancel': null });
    await press(/^Settings and docs/);
    await press('Sign in via latere.ai', panel()!);
    expect(document.querySelector('.device-code')?.textContent).toContain('ABCD-1234');
    // The timer that asks for the answer ends with the sign-in.
    await press('Cancel');
  });

  it('goes to the page of the sign-in where there are no codes', async () => {
    await menu({}, { 'POST /api/auth/device/start': noCode });
    await press(/^Settings and docs/);
    await press('Sign in via latere.ai', panel()!);
    expect(sentTo.href).toBe('/login?return_to=%2F');
  });

  it('says why when neither way works', async () => {
    await menu({ auth_redirect_enabled: false }, { 'POST /api/auth/device/start': noCode });
    await press(/^Settings and docs/);
    await press('Sign in via latere.ai', panel()!);
    expect(sentTo.href).toBe('');
    expect(dialogError()).toContain(en['auth.redirect_unavailable']);
  });
});
