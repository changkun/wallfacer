import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, wordsOf, type Answers } from '../../tests/page';
import type { BackupSettings } from '../api/types';
import SettingsPage from './SettingsPage.vue';

const NOTHING: BackupSettings = { folder: '', daily: false, making: false };
const MADE = { file: '/Volumes/Safe/wallfacer-mine-2026-12-26-090300.zip', at: '2026-12-26T09:03:00Z', bytes: 13_000_000, files: 812 };

beforeEach(() => vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] }));
afterEach(() => vi.useRealTimers());

/** The tab over a server that keeps what is chosen. */
async function open<Call extends string>(first: Partial<BackupSettings> = {}, answers?: Answers<Call>) {
  const now: BackupSettings = { ...NOTHING, ...first };
  const server = serve({
    'GET /api/backup': () => now,
    'PATCH /api/backup': (change: Partial<BackupSettings>) => Object.assign(now, change),
    'POST /api/backup': () => Object.assign(now, { making: true }),
  }, answers);
  await show(SettingsPage, { pinia: stores(), at: '/settings?tab=backup' });
  return { server, now };
}
const says = () => wordsOf(document.body);
const isOff = (name: string) => control(name).hasAttribute('disabled');
/** The console asks again while a backup is made. */
async function later() {
  vi.advanceTimersByTime(5000);
  await settle();
}

it('needs a folder before anything else', async () => {
  const { server } = await open();
  expect([isOff('Back up now'), isOff('Every day')]).toEqual([true, true]);
  await fill(field('Or enter its path'), '/Volumes/Safe');
  await press('Use');
  expect(server.sent('PATCH /api/backup')).toEqual([{ folder: '/Volumes/Safe' }]);
  expect(says()).toContain('/Volumes/Safe');
  expect([isOff('Back up now'), isOff('Every day')]).toEqual([false, false]);
  expect(says()).not.toContain('Or enter its path');

  await press('Change…');
  await fill(field('Or enter its path'), '~/safe');
  await press('Use');
  expect(says()).toContain('~/safe');
  expect(says()).not.toContain('Or enter its path');
});

it('says beside the field why a folder is not taken, and keeps the one before', async () => {
  await open({ folder: '/Volumes/Safe' }, { 'PATCH /api/backup': new Refusal(422, 'This folder is part of what is saved. Choose one outside of it.') });
  await press('Change…');
  await fill(field('Or enter its path'), '~/.wallfacer');
  await press('Use');
  expect(alerts().join()).toContain('This folder is part of what is saved.');
  await press('Cancel');
  expect(says()).toContain('/Volumes/Safe');
  expect(says()).not.toContain('Or enter its path');
});

it('makes a backup and shows it when it is there', async () => {
  const { now } = await open({ folder: '/Volumes/Safe' });
  expect(says()).toContain('wallfacer restore <file>');
  await press('Back up now');
  expect(isOff('Backing up…')).toBe(true);
  Object.assign(now, { making: false, last: MADE });
  await later();
  expect(says()).toMatch(/Last backup.*wallfacer-mine-2026-12-26-090300\.zip.*12\.4 MB/);
  expect(says()).toContain(`wallfacer restore ${MADE.file}`);
  expect(isOff('Back up now')).toBe(false);
});

it('says why the last try failed, and when the last good one was', async () => {
  await open({ folder: '/Volumes/Safe', daily: true, fault: 'gone', failed_at: '2026-12-26T09:03:00Z', last: { ...MADE, file: '/Volumes/My disk/a.zip' } });
  expect(says()).toMatch(/The last try failedThe folder is not there\. Connect its disk.*Last backup/);
  expect(says()).toContain('wallfacer restore "/Volumes/My disk/a.zip"');
});

it('switches the daily backup, and shows it off when that failed', async () => {
  const { server } = await open({ folder: '/Volumes/Safe' });
  await press('Every day');
  expect(server.sent('PATCH /api/backup')).toEqual([{ daily: true }]);
  expect(control('Every day').getAttribute('aria-checked')).toBe('true');
});

it('shows a switch that was not saved as it was', async () => {
  await open({ folder: '/Volumes/Safe' }, { 'PATCH /api/backup': new Refusal(500, 'The change could not be saved.') });
  await press('Every day');
  expect(control('Every day').getAttribute('aria-checked')).toBe('false');
});
