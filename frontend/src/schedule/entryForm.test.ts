import { describe, expect, it } from 'vitest';
import type { EditableEvent } from '../api/types';
import { withOffset, zoneHere } from '../lib/days';
import { emptyEntry, entryFormOf, eventOf, problemOfEntry, workOf, type EntryForm } from './entryForm';
import { NO_REMINDER } from './reminders';

const at = (day: number, hour = 0, minute = 0) => new Date(2027, 0, day, hour, minute).getTime();
const form = (over: Partial<EntryForm> = {}): EntryForm => ({ ...emptyEntry(at(4, 9, 20)), title: ' Review ', ...over });

describe('an event', () => {
  it('begins at the next full hour, or where the week was pressed', () => {
    expect(emptyEntry(at(4, 23, 20))).toMatchObject({ day: '2027-01-05', from: '00:00', to: '01:00' });
    expect(emptyEntry(at(4), at(6, 14, 30))).toMatchObject({ day: '2027-01-06', from: '14:30', to: '15:30' });
  });

  it('is sent with the time of here, and one that ends earlier than it begins ends on the day after', () => {
    expect(eventOf(form())).toEqual({ title: 'Review', place: '', text: '', start: withOffset(at(4, 10)), end: withOffset(at(4, 11)) });
    expect(eventOf(form({ from: '23:00', to: '01:00' })).end).toBe(withOffset(at(5, 1)));
  });

  it('of whole days ends at the midnight after the last one', () => {
    expect(eventOf(form({ allDay: true, lastDay: '2027-01-06' }))).toMatchObject({ start: withOffset(at(4)), end: withOffset(at(7)), all_day: true });
  });

  it('that takes place again says on which days, until the end of the last one', () => {
    expect(eventOf(form({ again: true, days: [1, 3], until: '2027-02-01' }))).toMatchObject({
      repeat: { at: '10:00', days: [1, 3], zone: zoneHere() }, until: withOffset(new Date(2027, 1, 1, 23, 59).getTime()),
    });
    expect(eventOf(form({ again: true, allDay: true, lastDay: '2027-01-06' }))).toMatchObject({ repeat: { at: '00:00' }, end: withOffset(at(5)) });
  });

  // Somebody who travels and corrects the title does not move the meeting.
  it('keeps its times and their time zone while they are not touched', () => {
    const event: EditableEvent = {
      id: 'a', title: 'Standup', start: '2027-01-04T09:00:00+09:00', end: '2027-01-04T09:30:00+09:00', repeat: { at: '09:00', days: [1], zone: 'Asia/Tokyo' },
    };
    const before = entryFormOf(event, { calendar: 'own', uid: 'a', workspace: 'one', remind: 10 });
    expect(eventOf({ ...before, title: 'Weekly' }, { form: before, event })).toMatchObject({ title: 'Weekly', start: event.start, repeat: event.repeat });
    // Nowhere on Earth is it this many minutes past the hour when the event begins.
    expect(eventOf({ ...before, from: '08:10', to: '08:40' }, { form: before, event }).repeat).toEqual({ at: '08:10', days: [1], zone: zoneHere() });
  });

  // Only those of other calendars go on for days, and the form has the time at which they end.
  it('that goes on for days still does when it begins later', () => {
    const event: EditableEvent = { id: 'a', calendar: 'work', title: 'Retreat', start: withOffset(at(8, 18)), end: withOffset(at(10, 14)) };
    const before = entryFormOf(event);
    expect(eventOf({ ...before, from: '19:00' }, { form: before, event })).toMatchObject({ calendar: 'work', start: withOffset(at(8, 19)), end: event.end });
    expect(eventOf({ ...before, day: '2027-01-09', to: '20:00' }, { form: before, event }).end).toBe(withOffset(at(10, 20)));
    expect(entryFormOf({ ...event, end: withOffset(at(9, 17)) }).moreDays).toBe(0);
  });

  it('fills the form as it is', () => {
    expect(entryFormOf({ id: 'a', title: 'Fair', place: 'Hall 2', all_day: true, start: withOffset(at(4)), end: withOffset(at(7)) })).toMatchObject({
      title: 'Fair', place: 'Hall 2', allDay: true, day: '2027-01-04', lastDay: '2027-01-06', remind: NO_REMINDER, again: false,
    });
  });
});

describe('work', () => {
  it('that is done once is a task that starts then', () => {
    expect(workOf(form({ kind: 'task', prompt: ' Tidy up ' }))).toEqual({
      path: '/tasks', body: { title: 'Review', prompt: 'Tidy up', flow: 'implement', scheduled_at: withOffset(at(4, 10)) },
    });
  });

  it('that is done again and again is a routine', () => {
    expect(workOf(form({ kind: 'task', prompt: 'Tidy up', again: true, days: [5], from: '16:00' }))).toEqual({
      path: '/routines', body: { title: 'Review', prompt: 'Tidy up', spawn_flow: 'implement', daily: { at: '16:00', days: [5], zone: zoneHere() } },
    });
  });
});

describe('what is missing is said', () => {
  const now = at(4, 9, 20);
  it.each<[Partial<EntryForm>, RegExp | '']>([
    [{}, ''], [{ title: ' ' }, /what it is/], [{ day: '' }, /the day/], [{ to: '' }, /the time/], [{ allDay: true, from: '', to: '' }, ''],
    [{ allDay: true, lastDay: '2027-01-03' }, /last day/], [{ again: true, until: '2027-01-03' }, /before it begins/],
    [{ kind: 'task' }, /agent should do/], [{ kind: 'task', prompt: 'x', to: '' }, ''], [{ kind: 'task', prompt: 'x', from: '08:00' }, /still to come/],
    [{ kind: 'task', prompt: 'x', from: '08:00', again: true }, ''], [{ from: '08:00' }, ''],
    [{ steps: { task: ' ' } }, /agent should do/], [{ steps: { task: ' ' }, from: '08:00', to: '09:00' }, ''], [{ steps: { task: ' ' }, from: '08:00', to: '09:00', again: true }, /agent should do/],
  ])('%j', (over, want) => {
    if (want) expect(problemOfEntry(form(over), now)).toMatch(want);
    else expect(problemOfEntry(form(over), now)).toBe('');
  });
});
