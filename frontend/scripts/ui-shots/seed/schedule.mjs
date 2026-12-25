// The events that the person put on the schedule themselves, as the server stores
// them.
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { day, later } from './clock.mjs';

const zone = new Intl.DateTimeFormat().resolvedOptions().timeZone;
const WEEKDAYS = [1, 2, 3, 4, 5];

const event = (id, title, start, minutes, more = {}) => ({ id, title, start, end: later(start, minutes * 60), ...more });
const wholeDays = (id, title, inDays, days, more = {}) => ({ id, title, start: day(-inDays, '00:00'), end: day(-inDays - days, '00:00'), all_day: true, ...more });

const EVENTS = [
  event('standup', 'Standup', day(30, '10:00'), 15, { place: 'https://meet.example.org/tally', repeat: { at: '10:00', days: WEEKDAYS, zone } }),
  event('week', 'Plan the week', day(30, '09:00'), 45, { repeat: { at: '09:00', days: [1], zone } }),
  event('release', 'Look at the release together', day(0, '16:30'), 30, { place: 'Room 2', text: 'Go through the notes of 0.9.\nDecide whether the export waits for 1.0.' }),
  event('user', 'Talk to an accountant about the export', day(-1, '14:00'), 45, { place: 'https://meet.example.org/export' }),
  event('design', 'Entries on two computers', day(-1, '14:30'), 60, { place: 'Room 2', text: 'Which computer wins when both changed the same entry?' }),
  event('meetup', 'Go meetup', day(-2, '18:30'), 150, { place: 'Library' }),
  wholeDays('fair', 'Trade fair', 4, 2, { place: 'Hall 3' }),
];
/** What happens at them. A reminder is some minutes before. */
const PLANS = {
  standup: { remind: 5 }, fair: { remind: -540 },
  week: { remind: 10, prepare: true, notes: true, write_up: true },
  user: { remind: 30, notes: true, write_up: true },
  release: { remind: 10, prepare: true, task: 'Collect what has landed since the last release and write the notes for 0.9 from it.' },
};

export function writeSchedule(config, workspace) {
  const folder = join(config, 'calendars');
  mkdirSync(folder, { recursive: true });
  writeFileSync(join(folder, 'own.json'), JSON.stringify(EVENTS, null, 2));
  const plans = Object.entries(PLANS).map(([uid, plan]) => ({ calendar: 'own', uid, workspace, ...plan, seen: new Date() }));
  writeFileSync(join(folder, 'plans.json'), JSON.stringify({ plans }, null, 2));
}
