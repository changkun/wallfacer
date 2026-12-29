import { beforeEach, expect, it } from 'vitest';
import { settle, stores } from '../../tests/page';
import type { View } from '../lib/display';
import { useDisplay } from './display';

const STANDARD: View = { layout: 'board', group: 'status', order: 'hand' };
const KEY = 'wallfacer-display:board';

beforeEach(() => {
  localStorage.clear();
  stores();
});

it('is the standard of the page until the person has chosen something, and again after a reset', () => {
  const display = useDisplay('board', STANDARD);
  expect([display.view.value, display.changed.value]).toEqual([STANDARD, false]);
  display.change({ layout: 'list', order: 'cost' });
  expect([display.view.value, display.changed.value]).toEqual([{ ...STANDARD, layout: 'list', order: 'cost' }, true]);
  display.reset();
  expect([display.view.value, display.changed.value, localStorage.getItem(KEY)]).toEqual([STANDARD, false, null]);
});

it('keeps only what differs, for each page of its own', () => {
  useDisplay('board', STANDARD).change({ layout: 'list', order: 'hand' });
  expect(JSON.parse(localStorage.getItem(KEY)!)).toEqual({ layout: 'list' });
  expect(useDisplay('plan', STANDARD).changed.value).toBe(false);
  // The page has another standard now, which counts for what the person has not chosen.
  stores();
  expect(useDisplay('board', { ...STANDARD, order: 'newest' }).view.value).toEqual({ ...STANDARD, layout: 'list', order: 'newest' });
});

it('leaves out what is no choice of the page any more', () => {
  localStorage.setItem(KEY, '{"layout":"timeline","order":"cost","rows":"project"}');
  const display = useDisplay('board', STANDARD, { layout: ['board', 'list'], group: ['status'], order: ['hand', 'cost'] });
  expect(display.view.value).toEqual({ ...STANDARD, order: 'cost' });
  display.change({ group: 'status' });
  expect(JSON.parse(localStorage.getItem(KEY)!)).toEqual({ order: 'cost' });
});

it('is the standard when what was kept cannot be read', () => {
  for (const kept of ['{', 'null', '7']) {
    localStorage.setItem(KEY, kept);
    stores();
    expect(useDisplay('board', STANDARD).view.value).toEqual(STANDARD);
  }
});

it('follows what the person chooses in another tab', async () => {
  const display = useDisplay('board', STANDARD);
  localStorage.setItem(KEY, '{"layout":"list"}');
  window.dispatchEvent(new StorageEvent('storage', { key: KEY, newValue: '{"layout":"list"}', storageArea: localStorage }));
  await settle();
  expect(display.view.value.layout).toBe('list');
});
