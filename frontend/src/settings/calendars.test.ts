import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { CalendarAccount, CalendarSettings } from '../api/types';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textIn, textsIn, type Answers } from '../../tests/page';
import SettingsPage from './SettingsPage.vue';

const NOTHING: CalendarSettings = { accounts: [], mac: false, google: { has_secret: false } };
const calendar = (id: string, name: string, account: string, hidden = false) => ({ id, name, account, hidden });
const WORK: CalendarAccount = {
  id: 'a1', kind: 'address', name: 'Work', of: 'calendar.example.com', calendars: [calendar('a1/x', 'Work', 'Work')],
  read_at: new Date(Date.now() - 5 * 60_000).toISOString(),
};
const MAC: CalendarAccount = {
  id: 'a2', kind: 'mac', name: 'This Mac', calendars: [calendar('a2/1', 'Family', 'iCloud'), calendar('a2/2', 'Birthdays', 'Other', true)],
  read_at: new Date().toISOString(),
};
const problem = (account: CalendarAccount, code: NonNullable<CalendarAccount['problem']>['code']): CalendarAccount =>
  ({ ...account, problem: { account: account.id, name: account.name, code, since: account.read_at! } });

/** The tab with a server that says what `now.is` holds. */
async function open<Call extends string>(first: CalendarSettings | Refusal, answers?: Answers<Call>) {
  const now = { is: first };
  const server = serve({ 'GET /api/calendars': () => now.is, 'POST /api/calendars/reload': () => now.is, 'PATCH /api/calendars/accounts/{id}': () => now.is }, answers);
  await show(SettingsPage, { pinia: stores(), at: '/settings?tab=calendars' });
  return { server, now };
}
const calendars = () => document.querySelector<HTMLElement>('section[aria-label="Calendars"]')!;
/** What stands in each row that is behind the one of the calendars. */
const rows = () => [...calendars().querySelectorAll('.row')].slice(1).map(textsIn);
const text = () => calendars().textContent!.replace(/\s+/g, ' ');
/** Chooses a command in the menu of an account. */
async function choose(account: string, command: string) {
  await press(`More for “${account}”`);
  await press(command, document.querySelector('[role="menu"]')!);
}
const ownApp = () => press('Own app', calendars());
const connect = (what: string) => press(`Connect ${what}`);
const offered = (what: string) => [...document.querySelectorAll('button')].some((b) => b.getAttribute('aria-label') === `Connect ${what}`);

beforeEach(() => vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }));
afterEach(() => vi.useRealTimers());
async function later() {
  await vi.advanceTimersByTimeAsync(4100);
  await settle();
}

it('connects the calendar at an address, and forgets the address', async () => {
  const { server, now } = await open(NOTHING, { 'POST /api/calendars/addresses': (): CalendarSettings => (now.is = { ...NOTHING, accounts: [WORK] }) });
  expect(text()).toContain('Not connected');
  expect((control('Connect iCal URL') as HTMLButtonElement).disabled).toBe(true);
  await fill(field('iCal URL'), ' https://calendar.example.com/secret.ics ');
  await connect('iCal URL');
  expect(server.sent('POST /api/calendars/addresses')).toEqual([{ address: 'https://calendar.example.com/secret.ics', name: '' }]);
  expect(text()).toContain('iCal URL · calendar.example.com · Synced 5m ago');
  expect(textIn(field('iCal URL'))).toBe('');
});

it('says why an address is not connected, and keeps it to be corrected', async () => {
  await open(NOTHING, { 'POST /api/calendars/addresses': new Refusal(422, 'There is no calendar at this address.') });
  await fill(field('iCal URL'), 'https://calendar.example.com/x');
  await connect('iCal URL');
  expect(alerts()).toEqual(['The calendar was not connected. There is no calendar at this address.']);
  expect(textIn(field('iCal URL'))).toBe('https://calendar.example.com/x');
});

it('says what to allow while macOS asks, and waits for the answer', async () => {
  const { server, now } = await open({ ...NOTHING, mac: true }, {
    'POST /api/calendars/mac': (): CalendarSettings => (now.is = { ...NOTHING, mac: true, connecting: { kind: 'mac' } }),
  });
  // What needs an app of one's own comes last, and its form is behind its row.
  expect(rows()).toEqual(['Apple Calendar Connect', 'iCal URL Connect', 'Own app Google']);
  expect(document.querySelectorAll('.btn:not(.quiet, .ghost)')).toHaveLength(0);
  await connect('Apple Calendar');
  expect(text()).toContain('Allow full access in the macOS dialog');
  await later();
  expect(text()).toContain('Allow full access in the macOS dialog');
  now.is = { ...NOTHING, mac: true, accounts: [MAC] };
  await later();
  expect(rows().slice(0, 3)).toEqual([expect.stringContaining('This Mac'), 'Family iCloud', 'Birthdays Other']);
  expect(offered('Apple Calendar')).toBe(false);
  const asked = server.sent('GET /api/calendars').length;
  await later();
  expect(server.sent('GET /api/calendars').length).toBe(asked);
});

it('says what to do when macOS does not allow it, and asks again', async () => {
  await open({ ...NOTHING, mac: true, connecting: { kind: 'mac', problem: 'not_permitted' } });
  expect(alerts()[0]).toMatch(/^The calendar was not connected\. macOS denied access\. .*System Settings › Privacy & Security > Calendars/);
  expect(offered('Apple Calendar')).toBe(true);
});

it('offers no Mac on another computer', async () => {
  await open(NOTHING);
  expect(text()).not.toContain('Apple Calendar');
});

it('connects the Mac again in its own row when it cannot be read any more', async () => {
  const broken = { ...NOTHING, mac: true, accounts: [{ ...problem(MAC, 'not_permitted'), name: 'Apple Calendar' }] };
  const { now } = await open(broken, { 'POST /api/calendars/mac': (): CalendarSettings => (now.is = { ...broken, connecting: { kind: 'mac' } }) });
  // Its name is its kind, which is there once.
  expect(text()).not.toContain('Apple Calendar · ');
  expect(text()).toContain('macOS denied access.');
  expect(text()).toContain('Showing events from the last sync.');
  expect(text()).toContain('Not synced');
  expect(offered('Apple Calendar'), 'a second row for the same').toBe(false);
  await press('Reconnect Apple Calendar');
  expect(text()).toContain('Allow full access in the macOS dialog');
  now.is = { ...broken, connecting: { kind: 'mac', problem: 'no_answer' } };
  await later();
  expect(alerts()).toEqual(['The calendar was not connected. The request timed out.']);
  expect(control('Reconnect Apple Calendar')).toBeTruthy();
});

it('connects Google through an app of the person', async () => {
  const page = 'https://accounts.google.com/o/oauth2/v2/auth?client_id=mine';
  const mine: CalendarSettings = { ...NOTHING, google: { client_id: 'mine', has_secret: true } };
  const { server, now } = await open(NOTHING, {
    'PUT /api/calendars/google/app': (): CalendarSettings => (now.is = mine),
    'POST /api/calendars/google': (): CalendarSettings => (now.is = { ...mine, connecting: { kind: 'google', page } }),
    'DELETE /api/calendars/connecting': (): CalendarSettings => (now.is = mine),
  });
  expect(offered('Google')).toBe(false);
  await ownApp();
  expect(control('Steps').getAttribute('href')).toBe('/docs/guide/calendars#a-google-account');
  await fill(field('Client ID'), 'mine');
  await fill(field('Client secret'), 'hush');
  await press('Save');
  expect(server.sent('PUT /api/calendars/google/app')).toEqual([{ client_id: 'mine', client_secret: 'hush' }]);
  expect(textIn(field('Client secret'))).toBe('');
  expect(field('Client secret').getAttribute('placeholder')).toBe('Saved');
  expect(document.querySelector('footer')).toBeNull();

  await connect('Google');
  expect(control(/Open Google/).getAttribute('href')).toBe(page);
  await press('Cancel');
  expect(text()).not.toContain('Open Google');
  await connect('Google');
  now.is = { ...mine, connecting: { kind: 'google', problem: 'denied' } };
  await later();
  expect(alerts()).toEqual(['The calendar was not connected. Access was denied.']);
});

it('has the person allow changes in an account at Google that is only read', async () => {
  const page = 'https://accounts.google.com/o/oauth2/v2/auth?client_id=mine';
  const mine = { ...calendar('a3/x', 'ana@example.com', 'ana@example.com'), only_read: true };
  const ana: CalendarAccount = { ...WORK, id: 'a3', kind: 'google', name: 'ana@example.com', of: 'ana@example.com', calendars: [mine] };
  const google = { client_id: 'mine', has_secret: true };
  const read: CalendarSettings = { ...NOTHING, google, accounts: [WORK, ana] };
  const { now } = await open(read, {
    'POST /api/calendars/accounts/a3/changes': (): CalendarSettings => (now.is = { ...read, connecting: { kind: 'google', account: 'a3', page } }),
  });
  await press('More for “Work”');
  expect(document.querySelector('[role="menu"]')!.textContent).not.toContain('Allow changes…');
  await press('More for “Work”');
  await choose('ana@example.com', 'Allow changes…');
  expect(control(/Open Google/).getAttribute('href')).toBe(page);
  expect(text()).toContain('select all permissions.');
  expect(offered('Google')).toBe(true); // Another account is not what the person is asked for.

  now.is = { ...read, connecting: { kind: 'google', account: 'a3', problem: 'denied' } };
  await later();
  expect(alerts()).toEqual(['Access was not changed. Access was denied.']);
  expect(control('Allow changes: ana@example.com')).toBeTruthy();
  now.is = { ...NOTHING, google, accounts: [WORK, { ...ana, calendars: [{ ...mine, only_read: false, writable: true }] }] };
  await choose('Work', 'Sync');
  await press('More for “ana@example.com”');
  expect(document.querySelector('[role="menu"]')!.textContent).not.toContain('Allow changes…');
});

it('keeps the app that was typed when it is refused, or takes it back', async () => {
  await open({ ...NOTHING, google: { client_id: 'old', has_secret: true } }, { 'PUT /api/calendars/google/app': new Refusal(500, 'The keyring is locked.') });
  await ownApp();
  await fill(field('Client ID'), 'new');
  await press('Save');
  expect(alerts()).toEqual(['The app was not saved. The keyring is locked.']);
  expect(textIn(field('Client ID'))).toBe('new');
  await press('Discard');
  expect(textIn(field('Client ID'))).toBe('old');
  await fill(field('Client ID'), 'newer');
  expect(alerts()).toEqual([]);
});

it('takes a new secret of the same app', async () => {
  const app = { ...NOTHING, google: { client_id: 'mine', has_secret: true } };
  const { server } = await open(app, { 'PUT /api/calendars/google/app': app, 'POST /api/calendars/google': new Refusal(500, 'The disk is full.') });
  await ownApp();
  await fill(field('Client secret'), 'hush');
  await press('Save');
  expect(server.sent('PUT /api/calendars/google/app')).toEqual([{ client_id: 'mine', client_secret: 'hush' }]);
  expect(document.querySelector('footer')).toBeNull();
  await connect('Google');
  expect(alerts()).toEqual(['The calendar was not connected. The disk is full.']);
});

it('hides and shows a calendar, and a switch stays where it was when that fails', async () => {
  const { server, now } = await open({ ...NOTHING, accounts: [MAC, WORK] });
  const on = (name: string) => control(name).getAttribute('aria-checked');
  expect([on('Family, iCloud'), on('Birthdays, Other')]).toEqual(['true', 'false']);
  expect(document.querySelectorAll('[role="switch"]')).toHaveLength(2); // one calendar alone is no choice
  now.is = { ...NOTHING, accounts: [{ ...MAC, calendars: [calendar('a2/1', 'Family', 'iCloud', true), MAC.calendars![1]] }, WORK] };
  await press('Family, iCloud');
  expect(server.sent('PATCH /api/calendars/accounts/a2')).toEqual([{ name: '', hidden: { 'a2/1': true } }]);
  expect(on('Family, iCloud')).toBe('false');
  server.answers({ 'PATCH /api/calendars/accounts/a2': new Refusal(500, 'The disk is full.') });
  await press('Family, iCloud');
  expect(on('Family, iCloud')).toBe('false');
  expect(useToastStore().toasts.at(-1)!.message).toBe('The calendar was not changed. The disk is full.');
});

it('renames an account, and removes one after a question', async () => {
  const { server, now } = await open({ ...NOTHING, accounts: [WORK] }, {
    'PATCH /api/calendars/accounts/a1': (body: { name: string }): CalendarSettings => (now.is = { ...NOTHING, accounts: [{ ...WORK, name: body.name }] }),
    'DELETE /api/calendars/accounts/a1': (): CalendarSettings => (now.is = NOTHING),
  });
  const dialog = useDialogStore();
  await choose('Work', 'Rename');
  dialog.setPromptValue(' Team ');
  dialog.accept();
  await settle();
  expect(server.sent('PATCH /api/calendars/accounts/a1')).toEqual([{ name: 'Team', hidden: {} }]);
  await choose('Team', 'Remove');
  expect(dialog.active).toMatchObject({ title: 'Remove “Team”?', danger: true });
  dialog.dismiss();
  await settle();
  expect(server.sent('DELETE /api/calendars/accounts/a1')).toHaveLength(0);
  await choose('Team', 'Remove');
  dialog.accept();
  await settle();
  expect(server.sent('DELETE /api/calendars/accounts/a1')).toHaveLength(1);
  expect(text()).toContain('Not connected');
});

it('reads everything at once, and follows what is read already', async () => {
  const { server, now } = await open({ ...NOTHING, accounts: [{ ...WORK, reading: true }] });
  expect(text()).toContain('Syncing…');
  now.is = { ...NOTHING, accounts: [problem(WORK, 'unreachable')] };
  await later();
  expect(text()).toContain('The calendar service did not respond.');
  now.is = { ...NOTHING, accounts: [WORK] };
  await choose('Work', 'Sync');
  expect(server.sent('POST /api/calendars/reload')).toHaveLength(1);
  expect(text()).not.toContain('did not answer');
});

it('does not say that there are none when they could not be loaded', async () => {
  await open(new Refusal(500, 'The list is damaged.'));
  expect(alerts()[0]).toContain('The calendars could not be loaded. The list is damaged.');
  expect(text()).not.toContain('Add calendar');
});
