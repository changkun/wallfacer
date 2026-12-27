import { describe, expect, it } from 'vitest';
import { aTask } from '../../tests/task';
import type { PlannedEvent } from '../api/types';
import { withOffset } from '../lib/days';
import { eventEntries, hoursOf, onDay, placed, runEntries, taskEntries, type Entry } from './entries';

const at = (day: number, hour = 0, minute = 0) => new Date(2027, 0, day, hour, minute).getTime();
const anEvent = (title: string, start: number, end: number, over: Partial<PlannedEvent> = {}): PlannedEvent =>
  ({ calendar: 'own', uid: title, title, start: withOffset(start), end: withOffset(end), ...over });
const entries = (...events: PlannedEvent[]) => eventEntries({ calendars: [{ id: 'own', account: '', name: 'Wallfacer' }], events });
const titles = (list: Entry[]) => list.map((e) => e.title);

describe('the entries of a day', () => {
  it('are what takes place on it, whole days first', () => {
    const all = entries(
      anEvent('Late', at(4, 23), at(5, 1)), anEvent('Lunch', at(5, 12), at(5, 13)), anEvent('Fair', at(4), at(7), { all_day: true }),
      anEvent('Before', at(4, 9), at(5)), anEvent('Bell', at(5), at(5)),
    );
    expect(titles(onDay(all, at(5)))).toEqual(['Fair', 'Late', 'Bell', 'Lunch']);
    expect(titles(onDay(all, at(6)))).toEqual(['Fair']);
    expect(titles(onDay(all, at(7)))).toEqual([]);
  });

  it('a whole day is the same day wherever the server is', () => {
    const [holiday] = entries({ calendar: 'own', uid: 'h', title: 'Holiday', start: '2027-01-05T00:00:00+13:00', end: '2027-01-06T00:00:00+13:00', all_day: true });
    expect([holiday.start, holiday.end]).toEqual([at(5), at(6)]);
  });

  it('has tasks that wait for their time', () => {
    const later = new Date(at(5, 9)).toISOString();
    const all = taskEntries([
      aTask({ id: 'c', title: 'Later', status: 'backlog', scheduled_at: later }),
      aTask({ id: 'd', title: 'Started', status: 'in_progress', scheduled_at: later }),
      aTask({ id: 'e', title: 'Any time', status: 'backlog' }),
    ]);
    expect(titles(all)).toEqual(['Later']);
  });

  it('has the runs of routines, and one that runs often is on the whole day', () => {
    const run = (routine: string, ms: number) => ({ routine, at: new Date(ms).toISOString() });
    const all = runEntries([run('a', at(5, 9)), run('b', at(5, 0, 20)), run('gone', at(5, 10)), run('a', at(6, 9))], [
      aTask({ id: 'a', title: 'Audit', kind: 'routine', routine_daily: { at: '09:00', zone: 'UTC' } }),
      aTask({ id: 'b', title: 'Watch', kind: 'routine', routine_interval_seconds: 3600 }),
    ]);
    expect(onDay(all, at(5)).map((e) => [e.title, e.allDay, e.start])).toEqual([['Watch', true, at(5)], ['Audit', false, at(5, 9)]]);
    expect(titles(onDay(all, at(6)))).toEqual(['Audit']);
    expect(new Set(all.map((e) => e.key)).size).toBe(3);
  });
});

describe('the place in the week', () => {
  const place = (...events: PlannedEvent[]) => placed(entries(...events), at(5)).map((p) => [p.entry.title, p.from, p.to, p.column, p.columns]);

  it('is beside what takes place at the same time', () => {
    expect(place(
      anEvent('A', at(5, 9), at(5, 11)), anEvent('B', at(5, 10), at(5, 12)), anEvent('C', at(5, 11), at(5, 12)), anEvent('D', at(5, 12), at(5, 13, 30)),
    )).toEqual([['A', 9, 11, 0, 2], ['B', 10, 12, 1, 2], ['C', 11, 12, 0, 2], ['D', 12, 13.5, 0, 1]]);
  });

  it('ends with the day, and what has no length can still be pressed', () => {
    expect(place(anEvent('Night', at(5, 22), at(6, 2)), anEvent('Early', at(4, 20), at(5, 6)))).toEqual([['Early', 0, 6, 0, 1], ['Night', 22, 24, 0, 1]]);
    const [[, from, to]] = place(anEvent('Bell', at(5, 23, 59), at(5, 23, 59)));
    expect(Number(to) - Number(from)).toBeGreaterThan(0.4);
    expect(to).toBeLessThanOrEqual(24);
  });

  it('has room for a line of text, also at the end of the hours that are shown', () => {
    const all = placed(entries(anEvent('A', at(5, 9), at(5, 9, 15)), anEvent('B', at(5, 9, 30), at(5, 10)), anEvent('C', at(5, 19, 50), at(5, 20))), at(5), 1, 20);
    expect(all.map((p) => [p.entry.title, p.from, p.to, p.columns])).toEqual([['A', 9, 10, 2], ['B', 9.5, 10.5, 2], ['C', 19, 20, 1]]);
  });
});

describe('the hours of a week', () => {
  const hours = (now?: number, ...events: PlannedEvent[]) => hoursOf([{ day: at(5), timed: entries(...events) }, { day: at(6), timed: [] }], now);

  it('are those of the day, and more when something is earlier or later', () => {
    expect(hours()).toEqual([8, 20]);
    expect(hours(undefined, anEvent('Run', at(5, 6, 30), at(5, 7)), anEvent('Film', at(5, 20), at(5, 22, 15)))).toEqual([6, 23]);
    expect(hours(undefined, anEvent('Bell', at(5, 21), at(5, 21)))).toEqual([8, 22]);
    expect(hours(undefined, anEvent('Night', at(5, 23), at(6, 2)))).toEqual([8, 24]);
    expect(hours(at(6, 5, 10))).toEqual([5, 20]);
  });
});
