// Days as the server names them, "2026-12-25": the person's own calendar days.
// They are taken apart by hand, because Date would read them as days in UTC.
import { date } from '../lib/format';

export interface Bar {
  label: string;
  value: number;
}

/** "Dec 25" */
export function dayName(day: string): string {
  const [year, month, dayOfMonth] = day.split('-').map(Number);
  return date(new Date(year, month - 1, dayOfMonth).getTime());
}

// More bars than this are too thin to point at.
const MOST = 92;

/** One bar for each day, or for several days together when the period is long. */
export function barsOf(days: { date: string; value: number }[]): { bars: Bar[]; each: number } {
  const each = Math.max(1, Math.ceil(days.length / MOST));
  const bars: Bar[] = [];
  // From the end, so that the last bar is a whole one.
  for (let end = days.length; end > 0; end -= each) {
    const part = days.slice(Math.max(0, end - each), end);
    const [first, last] = [dayName(part[0].date), dayName(part.at(-1)!.date)];
    bars.unshift({ label: first === last ? first : `${first} to ${last}`, value: part.reduce((sum, d) => sum + d.value, 0) });
  }
  return { bars, each };
}

/** The marks of an axis from 0 to just above the highest value: 0, 0.5, 1 for 0.8. */
export function marksUpTo(highest: number, whole = false): number[] {
  if (!(highest > 0)) return [0];
  const rough = highest / 3;
  const power = 10 ** Math.floor(Math.log10(rough));
  let step = [1, 2, 5, 10].map((n) => n * power).find((n) => n >= rough * 0.999)!;
  if (whole) step = Math.max(1, step);
  return Array.from({ length: Math.ceil(highest / step - 1e-9) + 1 }, (_, i) => Number((i * step).toPrecision(12)));
}
