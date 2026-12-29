// What the console asks of the server about one event: to read it as it can be
// changed, to save it and to delete it. An event of a connected calendar goes with
// the state in which it was read, so that what was changed elsewhere is not lost.
import type { Calendar, EditableEvent, PlannedEvent } from '../api/types';
import { getStored, setStored } from '../lib/storage';
import { call } from '../stores/call';
import { OWN } from './entries';

/** An event that was made here is always changed as a whole, and one alone can only be taken out. */
export type Reach = 'one' | 'all';

/** Reads an event as it can be changed: itself alone, or all of its series. */
export function loadEvent({ id = '', calendar, occurrence }: PlannedEvent, reach: Reach) {
  const query = calendar === OWN ? {} : { calendar, series: occurrence && reach === 'all' ? true : undefined };
  return call('GET /api/schedule/events/{id}', { id, query });
}

/** Deletes an event, one of a connected calendar as it was loaded. */
export function deleteEvent({ id = '', calendar, occurrence }: PlannedEvent, reach: Reach, loaded?: EditableEvent) {
  if (loaded) return call('DELETE /api/schedule/events/{id}', { id: loaded.id ?? '', query: { calendar, version: loaded.version } });
  return call('DELETE /api/schedule/events/{id}', { id, query: { occurrence: reach === 'one' ? occurrence : undefined } });
}

/** A name for a new event. With it, a calendar that takes one has a single event also when it is asked twice. */
export const newName = () => [...crypto.getRandomValues(new Uint8Array(16))].map((n) => n.toString(16).padStart(2, '0')).join('');

/** Saves a new event under a name, or one that is there already. */
export function saveEvent(event: Omit<EditableEvent, 'id'>, name: string, there?: EditableEvent) {
  if (there) return call('PUT /api/schedule/events/{id}', { id: there.id ?? '', body: { ...event, version: there.version } });
  return call('POST /api/schedule/events', { body: event.calendar ? { ...event, id: name } : event });
}

/** Those into which an event can be put, the own one first. */
export const writable = (calendars: Calendar[]) => calendars.filter((c) => c.writable && !c.hidden);

const LAST = 'wallfacer-schedule-calendar';

export const rememberCalendar = (id: string) => setStored(LAST, id);

/** The one that was chosen last, as long as it can be written to. */
export const usualCalendar = (calendars: Calendar[]) => writable(calendars).find((c) => c.id === getStored(LAST))?.id ?? OWN;
