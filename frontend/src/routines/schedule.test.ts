import { expect, it } from 'vitest';
import { INTERVALS, interval, intervalOf, lastRun, nextRun } from './schedule';

const now = Date.parse('2026-12-25T12:00:00Z');

it('says how often a routine runs in the unit a person would use', () => {
  expect(INTERVALS.map((i) => i.label).slice(0, 5)).toEqual(['Every minute', 'Every 5 minutes', 'Every 15 minutes', 'Every 30 minutes', 'Every hour']);
  expect(interval(1440)).toBe('Every day');
  expect(interval(90)).toBe('Every 1h 30m');
  expect(intervalOf({ routine_interval_seconds: 3600 })).toBe(60);
  expect(intervalOf({})).toBe(1);
});

it('says when it runs next', () => {
  const next = (over: object) => nextRun({ routine_enabled: true, ...over }, now, '');
  expect(next({ routine_next_run: '2026-12-25T12:05:30Z' })).toBe('Next run in 5m');
  expect(next({ routine_next_run: '2026-12-25T11:59:59Z' })).toBe('Running now');
  expect(next({})).toBe('Next run is being set');
  expect(next({ routine_enabled: false, routine_next_run: '2026-12-25T12:05:30Z' })).toBe('Paused');
});

it('says when it ran last', () => {
  expect(lastRun({ routine_last_fired_at: '2026-12-25T09:00:00Z' }, now)).toBe('Last run 3h ago');
  expect(lastRun({ routine_last_fired_at: '0001-01-01T00:00:00Z' }, now)).toBe('Has not run yet');
});
