import { describe, expect, it } from 'vitest';
import { markText, markTimes, readText, readTimes } from './clock';

const RECORDED = new Date(2026, 11, 30, 15, 12, 30);
const OPENED = new Date(2027, 2, 4, 3, 40, 0);
const again = (text: string) => readText(markText(text, RECORDED), OPENED);
const iso = (...parts: [number, number, number, number, number, number?]) => new Date(...parts).toISOString();

describe('the clock of the recording', () => {
  it('keeps the distance to what happened on the day of the recording', () => {
    expect(again(iso(2026, 11, 30, 15, 2, 30))).toBe(iso(2027, 2, 4, 3, 30));
    expect(again(iso(2026, 11, 30, 16, 12, 30))).toBe(iso(2027, 2, 4, 4, 40));
  });

  it('keeps the time on the clock of any other day', () => {
    expect(again(iso(2026, 11, 28, 10, 20, 5))).toBe(iso(2027, 2, 2, 10, 20, 5));
    expect(again(iso(2027, 0, 2, 18, 0))).toBe(iso(2027, 2, 7, 18, 0));
  });

  it('counts the days of a date', () => {
    expect(again('done on 2026-12-28.')).toBe('done on 2027-03-02.');
  });

  it('leaves the names of files and old dates as they are', () => {
    for (const text of ['notes/2026-12-24-plan-the-week', 'since 2019-01-01', '2020-06-01T10:00:00Z', 'port 8080']) expect(again(text)).toBe(text);
  });

  it('finds times in what is written inside a text', () => {
    const line = JSON.stringify({ kind: 'text', at: RECORDED.getTime() - 60_000 });
    expect(JSON.parse(again(line))).toEqual({ kind: 'text', at: OPENED.getTime() - 60_000 });
  });

  it('gives numbers back as numbers', () => {
    const value = { at: RECORDED.getTime() - 5000, tokens: 1200, list: [{ day: '2026-12-30' }] };
    const marked = markTimes(value, RECORDED);
    expect(marked).toEqual({ at: '@{ms-5}', tokens: 1200, list: [{ day: '@{d0}' }] });
    expect(readTimes(marked, OPENED)).toEqual({ at: OPENED.getTime() - 5000, tokens: 1200, list: [{ day: '2027-03-04' }] });
  });
});
