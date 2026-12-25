import { afterEach, describe, expect, it, vi } from 'vitest';
import { addDays, dateField, dayNamedBy, firstWeekday, momentField, startOfDay, startOfWeek, timeField, withOffset } from './days';

const at = (day: number, hour = 0, minute = 0) => new Date(2026, 11, day, hour, minute).getTime();

describe('days', () => {
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

  it('begin at midnight, and the same time some days later is found', () => {
    expect(startOfDay(at(25, 14, 3))).toBe(at(25));
    expect(addDays(at(30, 14, 3), 2)).toBe(new Date(2027, 0, 1, 14, 3).getTime());
  });

  it('a week begins on the day that is usual where the person lives', () => {
    expect([firstWeekday('de-DE'), firstWeekday('en-US')]).toEqual([1, 7]);
    // December 25, 2026 is a Friday.
    expect(dateField(startOfWeek(at(25, 9), 1))).toBe('2026-12-21');
    expect(dateField(startOfWeek(at(25, 9), 7))).toBe('2026-12-20');
    expect(dateField(startOfWeek(at(20, 9), 7))).toBe('2026-12-20');
  });

  it('are written as fields of a form have them', () => {
    expect([dateField(at(5, 7, 4)), timeField(at(5, 7, 4)), momentField(at(5, 7, 4))]).toEqual(['2026-12-05', '07:04', '2026-12-05T07:04']);
  });

  it.each([[-330, '+05:30'], [210, '-03:30'], [0, '+00:00'], [-60, '+01:00']])('%d minutes from UTC are written as %s', (offset, want) => {
    vi.spyOn(Date.prototype, 'getTimezoneOffset').mockReturnValue(offset);
    expect(withOffset(at(25, 14, 3))).toBe(`2026-12-25T14:03:00${want}`);
  });

  it('a day that the server names is the same day here', () => {
    expect(dayNamedBy('2026-12-25T00:00:00+13:00')).toBe(at(25));
  });
});
