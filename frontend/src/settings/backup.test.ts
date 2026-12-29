import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, wordsOf, type Answers } from '../../tests/page';
import type { BackupSettings } from '../api/types';
import SettingsPage from './SettingsPage.vue';

const NOTHING: BackupSettings = { folder: '', daily: false, making: false, restore: 'wallfacer restore <file>' };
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
    'GET /api/storage': { bytes: 0, tasks: 0 },
  }, answers);
  await show(SettingsPage, { pinia: stores(), at: '/settings?tab=backup' });
  return { server, now };
}
const says = () => wordsOf(document.body);
const folderRow = () => [...document.querySelectorAll('.row')].filter((row) => /Folder|Not set/.test(row.textContent!) || row.querySelector('input'));
const isOff = (name: string) => control(name).hasAttribute('disabled');
/** The console asks again while a backup is made. */
async function later() {
  vi.advanceTimersByTime(5000);
  await settle();
}

it('needs a folder before anything else', async () => {
  const { server } = await open();
  expect([isOff('Back up'), isOff('Daily backup')]).toEqual([true, true]);
  expect(folderRow(), 'one row for the folder').toHaveLength(1);
  await fill(field('Folder path'), '/Volumes/Safe');
  await press('Use');
  expect(server.sent('PATCH /api/backup')).toEqual([{ folder: '/Volumes/Safe' }]);
  expect(says()).toContain('/Volumes/Safe');
  expect([isOff('Back up'), isOff('Daily backup')]).toEqual([false, false]);
  expect(document.querySelector('[aria-label="Folder path"]')).toBeNull();

  await press('Change…');
  expect(folderRow()).toHaveLength(1);
  await fill(field('Folder path'), '~/safe');
  await press('Use');
  expect(says()).toContain('~/safe');
  expect(document.querySelector('[aria-label="Folder path"]')).toBeNull();
});

it('says beside the field why a folder is not taken, and keeps the one before', async () => {
  await open({ folder: '/Volumes/Safe' }, { 'PATCH /api/backup': new Refusal(422, 'This folder is part of the backup. Choose one outside of it.') });
  await press('Change…');
  await fill(field('Folder path'), '~/.wallfacer');
  await press('Use');
  expect(alerts().join()).toContain('This folder is part of the backup.');
  await press('Cancel');
  expect(says()).toContain('/Volumes/Safe');
  expect(document.querySelector('[aria-label="Folder path"]')).toBeNull();
});

it('makes a backup and shows it when it is there', async () => {
  const { now } = await open({ folder: '/Volumes/Safe' });
  expect(says(), 'there is nothing to put back').not.toContain('wallfacer restore');
  await press('Back up');
  expect(isOff('Backing up…')).toBe(true);
  const restore = `wallfacer restore -home '/srv/it is a try' ${MADE.file}`;
  Object.assign(now, { making: false, last: MADE, restore });
  await later();
  expect(says()).toMatch(/Latest.*12\.4 MB/);
  expect(says()).not.toContain('wallfacer restore');
  await press('Restore…');
  expect(says(), 'the server knows where its things are').toContain(restore);
  expect(isOff('Back up')).toBe(false);
});

it('says why the last try failed, and when the last good one was', async () => {
  await open({ folder: '/Volumes/Safe', daily: true, fault: 'gone', failed_at: '2026-12-26T09:03:00Z', last: MADE });
  expect(says()).toMatch(/FailedThe folder is missing\. Connect its disk.*Latest/);
});

it('switches the daily backup, and shows it off when that failed', async () => {
  const { server } = await open({ folder: '/Volumes/Safe' });
  await press('Daily backup');
  expect(server.sent('PATCH /api/backup')).toEqual([{ daily: true }]);
  expect(control('Daily backup').getAttribute('aria-checked')).toBe('true');
});

it('shows a switch that was not saved as it was', async () => {
  await open({ folder: '/Volumes/Safe' }, { 'PATCH /api/backup': new Refusal(500, 'The change could not be saved.') });
  await press('Daily backup');
  expect(control('Daily backup').getAttribute('aria-checked')).toBe('false');
});
