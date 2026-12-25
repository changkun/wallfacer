import { describe, expect, it } from 'vitest';
import { aTask } from '../../tests/task';
import type { PlannedEvent } from '../api/types';
import { withOffset } from '../lib/days';
import { eventEntries, onDay, placed, taskEntries, type Entry } from './entries';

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

  it('has routines that are switched on and tasks that wait for their time', () => {
    const later = new Date(at(5, 9)).toISOString();
    const all = taskEntries([
      aTask({ id: 'a', title: 'Audit', kind: 'routine', routine_enabled: true, routine_next_run: later }),
      aTask({ id: 'b', title: 'Paused', kind: 'routine', routine_enabled: false, routine_next_run: later }),
      aTask({ id: 'c', title: 'Later', status: 'backlog', scheduled_at: later }),
      aTask({ id: 'd', title: 'Started', status: 'in_progress', scheduled_at: later }),
      aTask({ id: 'e', title: 'Any time', status: 'backlog' }),
    ]);
    expect(titles(all)).toEqual(['Audit', 'Later']);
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
});
