// Days as the server names them, "2026-12-25": the person's own calendar days.
import { t } from '../i18n';
import { dayNamedBy } from '../lib/days';
import { date } from '../lib/format';

/** What a part of each bar stands for. */
export interface Part {
  name: string;
  color: string;
}
export interface Day {
  date: string;
  value: number;
  /** What the value is made of, as much as is known. */
  parts?: number[];
}
export interface Bar {
  label: string;
  /** Its first day, without the year: the scale has no room for more. */
  first: string;
  value: number;
  parts: number[];
}

/** "Dec 25" */
export const dayName = (day: string): string => date(dayNamedBy(day));

// More bars than this are too thin to point at.
const MOST = 92;

const sum = (all: number[]) => all.reduce((a, b) => a + b, 0);

/** One bar for each day, or for several days together when the period is long. */
export function barsOf(days: Day[]): { bars: Bar[]; each: number } {
  const each = Math.max(1, Math.ceil(days.length / MOST));
  const bars: Bar[] = [];
  // From the end, so that the last bar is a whole one.
  for (let end = days.length; end > 0; end -= each) {
    const part = days.slice(Math.max(0, end - each), end);
    const [first, last] = [dayName(part[0].date), dayName(part.at(-1)!.date)];
    const begins = dayNamedBy(part[0].date);
    bars.unshift({
      first: date(begins, begins),
      label: first === last ? first : t('{0} to {1}', first, last),
      value: sum(part.map((d) => d.value)),
      parts: (part[0].parts ?? []).map((_, i) => sum(part.map((d) => d.parts?.[i] ?? 0))),
    });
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
