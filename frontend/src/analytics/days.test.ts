import { afterEach, describe, expect, it, vi } from 'vitest';
import { barsOf, dayName, marksUpTo } from './days';

afterEach(() => vi.useRealTimers());

const days = (n: number) => Array.from({ length: n }, (_, i) => ({ date: new Date(Date.UTC(2026, 0, 1 + i)).toISOString().slice(0, 10), value: 1 }));

it('names a day as the server does, in every time zone', () => {
  vi.useFakeTimers({ now: new Date(2026, 11, 25) });
  expect(dayName('2026-12-01')).toBe('Dec 1');
  expect(dayName('2025-12-31')).toBe('Dec 31, 2025');
});

describe('barsOf', () => {
  it('has a bar for each day', () => {
    expect(barsOf(days(1)).bars).toHaveLength(1);
    expect(barsOf(days(90))).toMatchObject({ each: 1, bars: { length: 90 } });
  });
  it('joins days in a long period and loses none of them', () => {
    const { bars, each } = barsOf(days(365));
    expect(each).toBe(4);
    expect(bars.reduce((n, b) => n + b.value, 0)).toBe(365);
    expect(bars.at(-1)).toMatchObject({ value: 4 });
    expect(bars.at(-1)!.label).toMatch(/^Dec 28.* to Dec 31/);
  });
  it('adds up each part of the days that it joins', () => {
    const { bars } = barsOf(days(365).map((d) => ({ ...d, parts: [0.25, 0.75] })));
    expect(bars.at(-1)!.parts).toEqual([1, 3]);
  });
  it('is empty without days', () => {
    expect(barsOf([]).bars).toEqual([]);
  });
});

it.each([
  [0, false, [0]],
  [1.84, false, [0, 1, 2]],
  [0.8, false, [0, 0.5, 1]],
  [0.003, false, [0, 0.001, 0.002, 0.003]],
  [30, false, [0, 10, 20, 30]],
  [1, true, [0, 1]],
  [2, true, [0, 1, 2]],
])('marks an axis up to %d', (highest, whole, marks) => {
  expect(marksUpTo(highest, whole)).toEqual(marks);
});
