// Days and times as the person in front of the console has them, in the time zone
// of the browser.

/** "Europe/Berlin" */
export const zoneHere = () => new Intl.DateTimeFormat().resolvedOptions().timeZone;

/** The midnight at which the day of a moment begins. */
export function startOfDay(ms: number): number {
  return new Date(ms).setHours(0, 0, 0, 0);
}

/** The same time of day some days later. A day with a change of the clock has 23 or 25 hours. */
export function addDays(ms: number, days: number): number {
  const at = new Date(ms);
  return at.setDate(at.getDate() + days);
}

/** 1 for Monday to 7 for Sunday, on which the week begins where the person lives. */
export function firstWeekday(language = navigator.language): number {
  const locale = new Intl.Locale(language) as Intl.Locale & { getWeekInfo?: () => { firstDay: number }; weekInfo?: { firstDay: number } };
  return (locale.getWeekInfo?.() ?? locale.weekInfo)?.firstDay ?? 1;
}

/** The midnight at which the week of a moment begins. */
export function startOfWeek(ms: number, first = firstWeekday()): number {
  const day = startOfDay(ms);
  return addDays(day, -((new Date(day).getDay() - first + 7) % 7));
}

const two = (n: number) => String(Math.abs(n)).padStart(2, '0');

/** "2026-12-25", as a field for a date has it. */
export function dateField(ms: number): string {
  const at = new Date(ms);
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`;
}

/** "14:03", as a field for a time has it. */
export function timeField(ms: number): string {
  const at = new Date(ms);
  return `${two(at.getHours())}:${two(at.getMinutes())}`;
}

/** "2026-12-25T14:03", as a field for both has it. */
export const momentField = (ms: number) => `${dateField(ms)}T${timeField(ms)}`;

/** "2026-12-25T14:03:00+01:00". Unlike a time in UTC it also says on which day that is here. */
export function withOffset(ms: number): string {
  const at = new Date(ms);
  const east = -at.getTimezoneOffset();
  return `${momentField(ms)}:${two(at.getSeconds())}${east < 0 ? '-' : '+'}${two(Math.trunc(east / 60))}:${two(east % 60)}`;
}

/** The midnight here of the day that a time of the server names, wherever the server is. */
export const dayNamedBy = (at: string) => new Date(`${at.slice(0, 10)}T00:00`).getTime();
