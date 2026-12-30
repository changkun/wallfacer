// The times of the recording. What happened on the day of the recording is kept as the
// distance to that moment. Any other day is kept as so many days before or after, with its
// time on the clock, so that a meeting at ten is at ten for everybody who opens the demo.
//
// The recorder writes the marks and the demo reads them, so this file imports nothing.

const DAY_MS = 86_400_000;
/** What is further away is part of a text and stays as it is. */
const NEAR = { time: 400 * DAY_MS, date: 60 * DAY_MS };

const ISO = /\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)/g;
const DATE = /(?<=^|[^\w-]|\\n)\d{4}-\d\d-\d\d(?![\w-])/g;
const MILLISECONDS = /(?<![\w.-])1\d{12}(?![\w.])/g;
const MARK = /@\{(m?)(?:s(-?[\d.]+)|c(-?\d+) (\d\d):(\d\d):([\d.]+)|d(-?\d+))\}/g;

const two = (n: number) => String(n).padStart(2, '0');
const midnight = (at: Date) => new Date(at.getFullYear(), at.getMonth(), at.getDate()).getTime();
/** Rounded, because a day on which the clocks change is an hour shorter or longer. */
const daysBetween = (at: Date, now: Date) => Math.round((midnight(at) - midnight(now)) / DAY_MS);
const near = (at: Date, now: Date, what: keyof typeof NEAR = 'time') => Math.abs(at.getTime() - now.getTime()) < NEAR[what];
const dateOf = (at: Date) => `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}`;

function markOf(at: Date, now: Date, clock = false): string {
  const days = daysBetween(at, now);
  if (!days && !clock) return `s${(at.getTime() - now.getTime()) / 1000}`;
  return `c${days} ${two(at.getHours())}:${two(at.getMinutes())}:${at.getSeconds() + at.getMilliseconds() / 1000}`;
}

/** A time as it stands on the clock, also when it is one of today: for what comes at the same time each day. */
export const markClock = (time: string, now: Date) => `@{${markOf(new Date(time), now, true)}}`;

/** The text with a mark in place of each time in it. */
export function markText(text: string, now: Date): string {
  const marked = (m: '' | 'm') => (found: string) => {
    const at = new Date(m ? Number(found) : found);
    return near(at, now) ? `@{${m}${markOf(at, now)}}` : found;
  };
  return text.replace(ISO, marked('')).replace(MILLISECONDS, marked('m')).replace(DATE, (found) => {
    const at = new Date(`${found}T00:00:00`);
    return near(at, now, 'date') ? `@{d${daysBetween(at, now)}}` : found;
  });
}

/** The text with the times that its marks stand for, counted from now. */
export function readText(text: string, now: Date): string {
  return text.replace(MARK, (_, m: string, seconds?: string, days?: string, hours?: string, minutes?: string, rest?: string, date?: string) => {
    if (date !== undefined) return dateOf(new Date(now.getFullYear(), now.getMonth(), now.getDate() + Number(date)));
    const at = seconds !== undefined
      ? new Date(now.getTime() + Number(seconds) * 1000)
      : new Date(now.getFullYear(), now.getMonth(), now.getDate() + Number(days), Number(hours), Number(minutes), 0, Number(rest) * 1000);
    return m ? String(at.getTime()) : at.toISOString();
  });
}

function each(value: unknown, change: (leaf: string | number) => unknown): unknown {
  if (typeof value === 'string' || typeof value === 'number') return change(value);
  if (Array.isArray(value)) return value.map((one) => each(one, change));
  if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([name, one]) => [change(name), each(one, change)]));
  return value;
}

/** What is said in JSON, with marks in place of its times. A number becomes a text of one mark. */
export const markTimes = (value: unknown, now: Date) => each(value, (leaf) => {
  if (typeof leaf === 'string') return markText(leaf, now);
  const marked = markText(String(leaf), now);
  return marked.startsWith('@') ? marked : leaf;
});

/** The zone of the recording, which is that of the visitor now. */
const ZONE = /Etc\/GMT[+-]\d+/g;

/** The other way. */
export const readTimes = (value: unknown, now: Date) => each(value, (leaf) => {
  if (typeof leaf !== 'string') return leaf;
  if (!leaf.includes('@{')) return leaf.replace(ZONE, () => Intl.DateTimeFormat().resolvedOptions().timeZone);
  const read = readText(leaf, now);
  return /^@\{m[^}]*\}$/.test(leaf) ? Number(read) : read;
});
