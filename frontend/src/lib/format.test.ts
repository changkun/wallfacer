import { describe, expect, it } from 'vitest';
import { ago, amount, bytes, capital, cost, count, daily, date, dateTime, dayName, duration, elapsed, every, hourOfDay, listed, minutes, nearTime, percent, playTime, plural, quoted, sinceDay, sinceTime, time, tokens, until } from './format';
import { zoneHere } from './days';

const S = 1000, M = 60 * S, H = 60 * M, D = 24 * H;
const now = new Date(2026, 11, 25, 14, 3, 27).getTime();
const clock = (hour: number, minute = 0) => new Date(2026, 0, 1, hour, minute).getTime();
const before = (ms: number) => new Date(now - ms).toISOString();

describe('format', () => {
  it.each([
    [0, '0ms'], [420, '420ms'], [1500, '1.5s'], [2000, '2s'], [42 * S, '42s'], [3 * M + 20 * S, '3m 20s'], [60 * M, '1h'],
    [2 * H + 5 * M + 9 * S, '2h 5m'], [3 * D + 4 * H, '3d 4h'], [H + 9 * S, '1h'], [-1, ''], [NaN, ''],
  ])('duration %d is %s', (ms, want) => expect(duration(ms)).toBe(want));

  it('lists names, with a comma between all but the last two', () => {
    expect([[], ['A'], ['A', 'B'], ['A', 'B', 'C']].map(listed)).toEqual(['', 'A', 'A and B', 'A, B and C']);
    expect(quoted(['A', 'B'])).toBe('“A” and “B”');
  });

  it('writes a timeout in hours and minutes', () => {
    expect([5, 60, 90, 1440].map(minutes)).toEqual(['5m', '1h', '1h 30m', '1d']);
  });

  it.each([
    [-5 * S, 'just now'], [20 * S, 'just now'], [5 * M, '5m ago'], [3 * H, '3h ago'], [2 * D, '2d ago'], [40 * D, 'Nov 15'], [400 * D, 'Nov 20, 2025'],
  ])('%d ms before is %s', (ms, want) => expect(ago(before(ms), now)).toBe(want));

  // The server sends the zero time for "never", and no word for it here is wrong.
  it('has no words for a time that is not there', () => {
    for (const never of ['0001-01-01T00:00:00Z', '', null, undefined, 'soon']) {
      expect([ago(never, now), until(never, now), date(never), time(never), dateTime(never), elapsed(never, null, now)]).toEqual(['', '', '', '', '', '']);
    }
  });

  it('counts down', () => {
    expect(until(before(-(3 * H + 20 * M)), now)).toBe('in 3h 20m');
    expect(until(before(-90 * S), now)).toBe('in 1m 30s');
    expect(until(before(5 * S), now)).toBe('now');
  });

  it('measures to the end, or to now', () => {
    expect(elapsed(before(5 * M), before(2 * M), now)).toBe('3m');
    expect(elapsed(before(5 * M), null, now)).toBe('5m');
    expect([elapsed(before(999), null, now), elapsed(before(-S), null, now), elapsed(before(S), null, now)]).toEqual(['', '', '1s']);
  });

  it('writes a moment in English with the system\'s clock', () => {
    const at = new Date(2026, 11, 3, 9, 5, 7).getTime();
    const twelve = new Intl.DateTimeFormat(undefined, { hour: 'numeric' }).resolvedOptions().hour12;
    expect(dateTime(at, now)).toBe(`Dec 3, ${twelve ? '9:05 AM' : '09:05'}`);
    expect(time(at, true)).toBe(twelve ? '9:05:07 AM' : '09:05:07');
  });

  it('leaves the minutes out of a full hour where it has AM or PM', () => {
    const hour = (h: number, m = 0) => hourOfDay(new Date(2026, 11, 3, h, m).getTime());
    const twelve = new Intl.DateTimeFormat(undefined, { hour: 'numeric' }).resolvedOptions().hour12;
    expect([hour(8), hour(22), hour(8, 30)]).toEqual(twelve ? ['8 AM', '10 PM', '8:30 AM'] : ['08:00', '22:00', '08:30']);
  });

  it.each([
    [60, 'every minute'], [300, 'every 5 minutes'], [3600, 'every hour'], [5400, 'every 1h 30m'], [7200, 'every 2 hours'], [86400, 'every day'], [45, 'every 45 seconds'], [0, ''],
  ])('%d seconds is %s', (s, want) => expect(every(s)).toBe(want));

  it('never shows a small amount as nothing', () => {
    expect([0, 0.03, 0.42, 15.08, 1234.5, null].map(cost)).toEqual(['$0', '$0.03', '$0.42', '$15.08', '$1,234.50', '$0']);
    // Below one cent, two digits would say nothing.
    expect([0.0042, 0.005, 0.00999, 0.00001].map(cost)).toEqual(['$0.0042', '$0.005', '$0.01', '<$0.0001']);
    expect([0, 0.004, 0.5, 1].map(percent)).toEqual(['0%', '<1%', '50%', '100%']);
  });

  it('says how far into a recording something is', () => {
    expect([0, 7.9, 725, 3723, 36_000, -1].map(playTime)).toEqual(['0:00', '0:07', '12:05', '1:02:03', '10:00:00', '0:00']);
  });

  it('scales large numbers', () => {
    expect([0, 950, 1234, 999_960, 3_400_000].map(tokens)).toEqual(['0', '950', '1.2k', '1M', '3.4M']);
    expect([950, 1536, 5 * 1024 * 1024].map(bytes)).toEqual(['950 B', '1.5 KB', '5 MB']);
    expect([count(1234), plural(1, 'task'), plural(2, 'task'), plural(0, 'reply', 'replies')]).toEqual(['1,234', '1 task', '2 tasks', '0 replies']);
  });

  it.each([
    [undefined, 'Every day'], [[0, 1, 2, 3, 4, 5, 6], 'Every day'], [[5, 4, 3, 2, 1], 'Weekdays'], [[0, 6], 'Weekends'], [[0, 3, 1], 'Mon, Wed, Sun'],
  ])('the days %j are "%s"', (days, want) => expect(daily({ at: '09:00', days, zone: zoneHere() })).toBe(`${want} at ${time(clock(9))}`));

  it('names the time zone of a daily time that is not that of here', () => {
    expect(daily({ at: '18:05', zone: 'America/New_York' })).toBe(`Every day at ${time(clock(18, 5))}, New York time`);
  });

  it('says how long ago something was on the same day, and before that the day', () => {
    expect([2 * H, 14 * H, 15 * H, 20 * H, 2 * D].map((ms) => sinceDay(before(ms), now))).toEqual(['2h ago', '14h ago', 'Yesterday', 'Yesterday', 'Dec 23']);
    expect(sinceDay('', now)).toBe('');
  });
  it('names the days around this one, and the others by their weekday', () => {
    expect([-2, -1, 0, 1, 2].map((n) => dayName(now + n * D, now))).toEqual(['Wednesday', 'Yesterday', 'Today', 'Tomorrow', 'Sunday']);
  });

  it('writes a time that was set with its day, and none as nothing', () => {
    const nine = time(clock(9));
    expect(['2026-12-25T09:00', '2026-12-26T09:00', '2026-12-29T09:00', '2027-01-04T09:00', '2027-12-04T09:00', ''].map((at) => nearTime(at, now)))
      .toEqual([`Today, ${nine}`, `Tomorrow, ${nine}`, `Dec 29, ${nine}`, `Jan 4, ${nine}`, `Dec 4, 2027, ${nine}`, '']);
  });

  it('writes since when with the day once that is a day ago', () => {
    const [five, later] = [time(clock(9, 5)), new Date(2026, 11, 25, 9, 6).getTime()];
    expect(['2026-12-25T09:05', '2026-12-24T09:07', '2026-12-24T09:05'].map((at) => sinceTime(at, later))).toEqual([five, time(clock(9, 7)), `Dec 24, ${five}`]);
  });

  it('writes an amount that was set without empty cents', () => {
    expect([5, 2.5, 1200].map(amount)).toEqual(['$5', '$2.50', '$1,200']);
  });

  it('begins a line with a capital letter', () => {
    expect(['every hour', 'GitHub', ''].map(capital)).toEqual(['Every hour', 'GitHub', '']);
  });
});
