// When a person can be reminded of an event, in minutes before it begins. An event
// of whole days begins at midnight, so nine in the morning of the day is 540 after.
export const NO_REMINDER = 100_000;

const TIMED = [
  [0, 'When it begins'], [5, '5 minutes before'], [10, '10 minutes before'], [15, '15 minutes before'], [30, '30 minutes before'],
  [60, '1 hour before'], [1440, '1 day before'],
] as const;
const WHOLE_DAY = [[-540, 'At 9 in the morning'], [360, 'At 6 in the evening before'], [900, 'At 9 in the morning before'], [9540, 'A week before']] as const;

/** What somebody who wants to be reminded gets at first. */
export const usualReminder = (allDay: boolean) => (allDay ? -540 : 10);

export function reminders(allDay: boolean) {
  return [{ value: NO_REMINDER, label: 'No reminder' }, ...(allDay ? WHOLE_DAY : TIMED).map(([value, label]) => ({ value: value as number, label }))];
}
