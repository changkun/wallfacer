// How the console writes times, amounts and counts. Every screen takes them
// from here, so that one value reads the same everywhere. The console is in
// English, so the words are English on every system; only the clock (12 or 24
// hours) follows the system.
import type { Daily } from '../api/types.gen';
import { addDays, startOfDay, zoneHere } from './days';

const SECOND = 1000;
const MINUTE = 60 * SECOND;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

type Instant = string | number | null | undefined;

/** Milliseconds since 1970, or NaN. The server writes "never" as year 1. */
export function instant(at: Instant): number {
  if (at === null || at === undefined || at === '') return NaN;
  const ms = typeof at === 'number' ? at : Date.parse(at);
  return ms > 0 ? ms : NaN;
}

/** "42s", "3m 20s", "2h 5m", "3d 4h": at most two units, the smaller one left out when zero. */
export function duration(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return '';
  if (ms < SECOND) return `${Math.round(ms)}ms`;
  if (ms < 10 * SECOND) return `${Number((ms / SECOND).toFixed(1))}s`;
  const units: [number, string][] = [[DAY, 'd'], [HOUR, 'h'], [MINUTE, 'm'], [SECOND, 's']];
  const i = units.findIndex(([size]) => ms >= size);
  const [size, name] = units[i];
  const whole = `${Math.floor(ms / size)}${name}`;
  const next = units[i + 1];
  if (!next) return whole;
  const rest = Math.floor((ms % size) / next[0]);
  return rest ? `${whole} ${rest}${next[1]}` : whole;
}

/** A timeout, which is kept in minutes: "45m", "1h 30m". */
export function minutes(n: number): string {
  return duration(n * MINUTE);
}

/** The same without seconds, for what is on the screen while it grows: "<1m", "34m", "2h 5m". */
export const wholeMinutes = (ms: number) => (ms < MINUTE ? '<1m' : duration(Math.floor(ms / MINUTE) * MINUTE));

/** The same in one unit, for a glance: "<1m", "34m", "2h", "5d". */
export function roughly(ms: number): string {
  const unit = ([[DAY, 'd'], [HOUR, 'h'], [MINUTE, 'm']] as const).find(([size]) => ms >= size);
  return unit ? `${Math.floor(ms / unit[0])}${unit[1]}` : '<1m';
}

/** How long ago, in one unit: "just now", "5m ago", "3h ago", "2d ago"; the date after a month. */
export function ago(at: Instant, now: number): string {
  const ms = instant(at);
  if (Number.isNaN(ms)) return '';
  const past = now - ms;
  if (past < MINUTE) return 'just now';
  return past < 30 * DAY ? `${roughly(past)} ago` : date(ms, now);
}

/** "2h ago" on the same day, then "Yesterday", and then "Dec 27". For a list in which the day counts. */
export function sinceDay(at: Instant, now: number): string {
  const ms = instant(at);
  if (Number.isNaN(ms)) return '';
  const [today, yesterday] = [now, addDays(now, -1)].map(startOfDay);
  if (startOfDay(ms) >= today) return ago(ms, now);
  return startOfDay(ms) === yesterday ? dayName(ms, now) : date(ms, now);
}

/** The time left: "in 3h 20m", or "now" once it has come. Seconds count only at the end. */
export function until(at: Instant, now: number): string {
  const ms = instant(at);
  if (Number.isNaN(ms)) return '';
  const left = ms - now;
  const step = left < 2 * MINUTE ? SECOND : MINUTE;
  return left < SECOND ? 'now' : `in ${duration(Math.floor(left / step) * step)}`;
}

/** The time between two events; up to now while the second has not happened. Less than a second is not told. */
export function elapsed(from: Instant, to: Instant, now: number): string {
  const start = instant(from);
  const end = instant(to);
  const seconds = Math.floor(((Number.isNaN(end) ? now : end) - start) / SECOND);
  return seconds > 0 ? duration(seconds * SECOND) : '';
}

function hourCycle(): 'h12' | 'h23' {
  const system = new Intl.DateTimeFormat(undefined, { hour: 'numeric' }).resolvedOptions().hourCycle;
  return system === 'h11' || system === 'h12' ? 'h12' : 'h23';
}

/** "Dec 25", with the year when it is not the current one. */
export function date(at: Instant, now: number = Date.now()): string {
  const ms = instant(at);
  if (Number.isNaN(ms)) return '';
  const thisYear = new Date(ms).getFullYear() === new Date(now).getFullYear();
  return new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: thisYear ? undefined : 'numeric' }).format(ms);
}

/** "December 2026" for the month 2026-12. */
export function monthName(month: string): string {
  const [year, number] = month.split('-').map(Number);
  return new Intl.DateTimeFormat('en-US', { month: 'long', year: 'numeric' }).format(new Date(year, number - 1));
}

const clockFormat = (seconds = false) => {
  const cycle = hourCycle();
  return new Intl.DateTimeFormat('en-US', {
    hour: cycle === 'h12' ? 'numeric' : '2-digit', minute: '2-digit', second: seconds ? '2-digit' : undefined, hourCycle: cycle,
  });
};

/** "14:03", or "14:03:27" where seconds matter, as in a log. */
export function time(at: Instant, seconds = false): string {
  const ms = instant(at);
  return Number.isNaN(ms) ? '' : clockFormat(seconds).format(ms).replaceAll('\u202f', ' ');
}

/** A full hour, as at the side of a day: "14:00", and "2 PM" where the hours have AM and PM. */
export const hourOfDay = (at: Instant): string => time(at).replace(/:00(?= [AP]M$)/, '');

/** "14:00 – 14:45", "2:00 – 2:45 PM", and one time alone where both are the same. */
export function times(from: number, to: number): string {
  if (from === to) return time(from);
  // Of two days, formatRange adds the dates.
  if (startOfDay(from) !== startOfDay(to)) return `${time(from)} – ${time(to)}`;
  return clockFormat().formatRange(from, to).replaceAll('\u202f', ' ').replaceAll('\u2009', ' ');
}

/** "Dec 25, 14:03". For the tooltip of a relative time, and wherever the moment matters. */
export function dateTime(at: Instant, now: number = Date.now()): string {
  const day = date(at, now);
  return day && `${day}, ${time(at)}`;
}

/** "every hour" is "Every hour" at the beginning of a line. */
export const capital = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

/** "14:03", and "Dec 24, 14:03" once that is a day ago. For what has lasted since then. */
export function sinceTime(at: Instant, now: number): string {
  return now - instant(at) < DAY ? time(at) : dateTime(at, now);
}

/** "Mon" for 1, "Sun" for 0; or "Monday". */
export function weekday(day: number, length: 'short' | 'long' = 'short'): string {
  return new Intl.DateTimeFormat('en-US', { weekday: length }).format(new Date(2026, 1, 1 + day)); // A Sunday.
}

/** "Today", "Tomorrow", "Yesterday" or "Monday", for the heading over a day. */
export function dayName(at: Instant, now: number): string {
  const day = startOfDay(instant(at));
  const near = [-1, 0, 1].findIndex((n) => day === startOfDay(addDays(now, n)));
  return near >= 0 ? ['Yesterday', 'Today', 'Tomorrow'][near] : weekday(new Date(day).getDay(), 'long');
}

const HALF_A_YEAR = 182 * DAY;
/** "Tomorrow, 09:00", and "Dec 25, 09:00" for a day that is further away. For a time that a person has set. A day soon in the next year needs no year. */
export function nearTime(at: Instant, now: number = Date.now()): string {
  const ms = instant(at);
  if (Number.isNaN(ms)) return '';
  const near = [-1, 0, 1].some((n) => startOfDay(ms) === startOfDay(addDays(now, n)));
  const isSoon = ms > now && ms - now < HALF_A_YEAR;
  return `${near ? dayName(ms, now) : date(ms, isSoon ? ms : now)}, ${time(ms)}`;
}

/** "Every day", "Weekdays", "Mon, Wed". No days at all are every day. */
export function onDays(days: readonly number[]): string {
  const chosen = [...new Set(days)].sort((a, b) => (a || 7) - (b || 7));
  const known: Record<string, string> = { '': 'Every day', '1,2,3,4,5,6,0': 'Every day', '1,2,3,4,5': 'Weekdays', '6,0': 'Weekends' };
  return known[chosen.join()] ?? chosen.map((d) => weekday(d)).join(', ');
}

/** "Every day at 09:00", "Weekdays at 09:00", "Mon, Wed at 09:00". Names the time zone when it is not that of here. */
export function daily({ at, days, zone }: Daily): string {
  const [hours, minutes] = at.split(':').map(Number);
  const where = zone === zoneHere() ? '' : `, ${zone.split('/').at(-1)!.replaceAll('_', ' ')} time`;
  return `${onDays(days ?? [])} at ${time(new Date(2026, 0, 1, hours, minutes).getTime())}${where}`;
}

/** "0:07", "12:05", "1:02:03": how far into a recording. */
export function playTime(seconds: number): string {
  const whole = Math.max(0, Math.floor(seconds));
  const [h, m, s] = [Math.floor(whole / 3600), Math.floor(whole / 60) % 60, whole % 60].map(String);
  return `${h === '0' ? m : `${h}:${m.padStart(2, '0')}`}:${s.padStart(2, '0')}`;
}

/** "every 5 minutes", "every hour", "every day", "every 1h 30m". */
export function every(seconds: number): string {
  if (!(seconds > 0)) return '';
  const units: [number, string][] = [[86400, 'day'], [3600, 'hour'], [60, 'minute'], [1, 'second']];
  const [size, name] = units.find(([s]) => seconds % s === 0) ?? units[3];
  const n = seconds / size;
  if (n === 1) return `every ${name}`;
  // 90 minutes read better as hours and minutes.
  if (name === 'minute' && n > 60) return `every ${duration(seconds * SECOND)}`;
  return `every ${plural(n, name)}`;
}

/** "$12.34". Below one cent it has the digits it needs, "$0.0042", and never reads "$0.00". */
export function cost(usd: number | null | undefined): string {
  const n = usd ?? 0;
  if (n === 0) return '$0';
  if (n < 0.0001) return '<$0.0001';
  return `$${n.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: n < 0.01 ? 4 : 2 })}`;
}

/** "$5", "$2.50": an amount that a person has set. */
export const amount = (usd: number) => cost(usd).replace(/\.00$/, '');

/** "1,234" */
export function count(n: number | null | undefined): string {
  return (n ?? 0).toLocaleString('en-US');
}

/** "1 task", "3 tasks", "1,204 tasks". */
export function plural(n: number, one: string, many = `${one}s`): string {
  return `${count(n)} ${n === 1 ? one : many}`;
}

/** "+84 −12": the lines that a change adds, and those that it takes away. */
export function linesOf({ added, removed }: { added: number; removed: number }): string {
  return [added && `+${count(added)}`, removed && `−${count(removed)}`].filter(Boolean).join(' ');
}

/** "A", "A and B", "A, B and C" */
export function listed(names: string[]): string {
  return names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`;
}

/** "“A”, “B” and “C”", for titles that somebody wrote. */
export const quoted = (names: string[]) => listed(names.map((n) => `“${n}”`));

function scaled(n: number, step: number, units: string[]): string {
  let i = 0;
  while (i < units.length - 1 && Math.round(n * (i ? 10 : 1)) / (i ? 10 : 1) >= step) { n /= step; i++; }
  return `${i ? Number(n.toFixed(n < 100 ? 1 : 0)) : n}${units[i]}`;
}

/** Tokens, which run into millions: "950", "1.2k", "3.4M". */
export function tokens(n: number | null | undefined): string {
  return scaled(n ?? 0, 1000, ['', 'k', 'M', 'B']);
}

/** "950 B", "1.2 KB", "3.4 MB". */
export function bytes(n: number | null | undefined): string {
  return scaled(n ?? 0, 1024, [' B', ' KB', ' MB', ' GB', ' TB']);
}

/** "12%" of a ratio between 0 and 1; something small is "<1%", never "0%". */
export function percent(ratio: number): string {
  if (ratio > 0 && ratio < 0.01) return '<1%';
  return `${Math.round(ratio * 100)}%`;
}

/** "1st", "2nd", "13th" */
export function nth(n: number): string {
  const ending = { one: 'st', two: 'nd', few: 'rd', other: 'th', zero: 'th', many: 'th' }[new Intl.PluralRules('en', { type: 'ordinal' }).select(n)];
  return `${n}${ending}`;
}

/** An address without what every address begins with. */
export const shortAddress = (address: string) => address.replace(/^https?:\/\//, '').replace(/\/$/, '');
