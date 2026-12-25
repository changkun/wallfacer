// What the console asks of the server about one event: to read it as it can be
// changed, to save it and to delete it. An event of a connected calendar goes with
// the state in which it was read, so that what was changed elsewhere is not lost.
import { api } from '../api/client';
import type { Calendar, EditableEvent, PlannedEvent } from '../api/types';
import { getStored, setStored } from '../lib/storage';
import { OWN } from './entries';

const EVENTS = '/api/schedule/events';

function addressOf(id: string, query: Record<string, string | undefined>) {
  const given = Object.entries(query).filter((q): q is [string, string] => !!q[1]);
  return `${EVENTS}/${encodeURIComponent(id)}${given.length ? `?${new URLSearchParams(given)}` : ''}`;
}

/** An event that was made here is always changed as a whole, and one alone can only be taken out. */
export type Reach = 'one' | 'all';

/** Reads an event as it can be changed: itself alone, or all of its series. */
export function loadEvent({ id = '', calendar, occurrence }: PlannedEvent, reach: Reach) {
  return api<EditableEvent>('GET', addressOf(id, calendar === OWN ? {} : { calendar, series: occurrence && reach === 'all' ? 'true' : undefined }));
}

/** Deletes an event, one of a connected calendar as it was loaded. */
export function deleteEvent({ id = '', calendar, occurrence }: PlannedEvent, reach: Reach, loaded?: EditableEvent) {
  return api('DELETE', loaded ? addressOf(loaded.id, { calendar, version: loaded.version }) : addressOf(id, { occurrence: reach === 'one' ? occurrence : undefined }));
}

/** A name for a new event. With it, a calendar that takes one has a single event also when it is asked twice. */
export const newName = () => [...crypto.getRandomValues(new Uint8Array(16))].map((n) => n.toString(16).padStart(2, '0')).join('');

/** Saves a new event under a name, or one that is there already. */
export function saveEvent(event: Omit<EditableEvent, 'id'>, name: string, there?: EditableEvent) {
  if (there) return api<EditableEvent>('PUT', addressOf(there.id, {}), { ...event, version: there.version });
  return api<EditableEvent>('POST', EVENTS, event.calendar ? { ...event, id: name } : event);
}

/** Those into which an event can be put, the own one first. */
export const writable = (calendars: Calendar[]) => calendars.filter((c) => c.writable && !c.hidden);

const LAST = 'wallfacer-schedule-calendar';

export const rememberCalendar = (id: string) => setStored(LAST, id);

/** The one that was chosen last, as long as it can be written to. */
export const usualCalendar = (calendars: Calendar[]) => writable(calendars).find((c) => c.id === getStored(LAST))?.id ?? OWN;
