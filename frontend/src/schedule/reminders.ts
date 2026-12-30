// When a person can be reminded of an event, in minutes before it begins. An event
// of whole days begins at midnight, so nine in the morning of the day is 540 after.
import { t } from '../i18n';

export const NO_REMINDER = 100_000;

const TIMED = [
  [0, t('At the start')], [5, t('5 minutes before')], [10, t('10 minutes before')], [15, t('15 minutes before')],
  [30, t('30 minutes before')], [60, t('1 hour before')], [1440, t('1 day before')],
] as const;
const WHOLE_DAY = [
  [-540, t('On the day at 9 AM')], [360, t('The day before at 6 PM')], [900, t('The day before at 9 AM')],
  [9540, t('1 week before')],
] as const;

/** What somebody who wants to be reminded gets at first. */
export const usualReminder = (allDay: boolean) => (allDay ? -540 : 10);

export function reminders(allDay: boolean) {
  return [{ value: NO_REMINDER, label: t('None') }, ...(allDay ? WHOLE_DAY : TIMED).map(([value, label]) => ({ value: value as number, label }))];
}
