// When a person can be reminded of an event, in minutes before it begins. An event
// of whole days begins at midnight, so nine in the morning of the day is 540 after.
export const NO_REMINDER = 100_000;

// The short form is for a line in which others stand, behind the mark of a bell.
const TIMED = [
  [0, 'At the start', 'At start'], [5, '5 minutes before', '5 min'], [10, '10 minutes before', '10 min'], [15, '15 minutes before', '15 min'],
  [30, '30 minutes before', '30 min'], [60, '1 hour before', '1 hour'], [1440, '1 day before', '1 day'],
] as const;
const WHOLE_DAY = [
  [-540, 'On the day at 9 AM', '9 AM'], [360, 'The day before at 6 PM', '1 day, 6 PM'], [900, 'The day before at 9 AM', '1 day, 9 AM'],
  [9540, '1 week before', '1 week'],
] as const;

/** What somebody who wants to be reminded gets at first. */
export const usualReminder = (allDay: boolean) => (allDay ? -540 : 10);

export function reminders(allDay: boolean) {
  return [{ value: NO_REMINDER, label: 'None' }, ...(allDay ? WHOLE_DAY : TIMED).map(([value, label]) => ({ value: value as number, label }))];
}
export const shortReminder = (minutes: number) => [...TIMED, ...WHOLE_DAY].find(([value]) => value === minutes)?.[2];
