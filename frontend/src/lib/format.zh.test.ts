import { beforeAll, expect, it } from 'vitest';
import { language, speak } from '../i18n';

type Format = typeof import('./format');
let f: Format;
beforeAll(async () => {
  await speak('zh');
  f = await import('./format');
});

const [SECOND, MINUTE, HOUR, DAY] = [1000, 60_000, 3_600_000, 86_400_000];
const now = new Date(2026, 11, 25, 14, 3, 27).getTime();

it('writes how long something takes', () => {
  expect(language).toBe('zh');
  expect([42 * SECOND, 5 * MINUTE, 200 * SECOND, 125 * MINUTE, 3 * DAY + 4 * HOUR, 2 * HOUR, 250].map(f.duration))
    .toEqual(['42 秒', '5 分钟', '3 分 20 秒', '2 小时 5 分', '3 天 4 小时', '2 小时', '250 毫秒']);
  expect([f.wholeMinutes(20 * SECOND), f.roughly(125 * MINUTE)]).toEqual(['不到 1 分钟', '2 小时']);
});

it('writes when something was and will be', () => {
  expect([now - 10 * SECOND, now - 5 * MINUTE, now - 3 * HOUR, now - 2 * DAY, now - 40 * DAY].map((at) => f.ago(at, now))).toEqual(['刚刚', '5 分钟前', '3 小时前', '2 天前', '11月15日']);
  expect([f.sinceDay(now - DAY, now), f.dayName(now, now), f.dayName(now + DAY, now), f.dayName(now + 3 * DAY, now)]).toEqual(['昨天', '今天', '明天', '星期一']);
  expect([f.until(now + 200 * MINUTE, now), f.until(now, now)]).toEqual(['3 小时 20 分后', '现在']);
});

it('writes dates and times, with 24 hours', () => {
  expect([f.date(now, now), f.date(now, now + 30 * DAY), f.monthName('2026-12')]).toEqual(['12月25日', '2026年12月25日', '2026年12月']);
  expect([f.time(now), f.time(now, true), f.hourOfDay(new Date(2026, 0, 1, 9).getTime())]).toEqual(['14:03', '14:03:27', '09:00']);
  expect([f.dateTime(now, now), f.nearTime(now + DAY, now), f.times(now, now + HOUR)]).toEqual(['12月25日 14:03', '明天 14:03', '14:03–15:03']);
});

it('writes what is done again and again', () => {
  expect([f.onDays([]), f.onDays([1, 2, 3, 4, 5]), f.onDays([0, 6]), f.onDays([1, 3])]).toEqual(['每天', '工作日', '周末', '周一、周三']);
  expect([300, 3600, 86400, 5400].map(f.every)).toEqual(['每 5 分钟', '每小时', '每天', '每 1 小时 30 分']);
  expect(f.daily({ at: '09:00', days: [], zone: 'Pacific/Auckland' })).toBe('每天 09:00（Auckland 时间）');
});

it('writes numbers and lists', () => {
  expect([f.count(1234), f.nth(3), f.cost(12.34), f.tokens(1200)]).toEqual(['1,234', '第 3 位', '$12.34', '1.2k']);
  expect([f.listed(['A', 'B', 'C']), f.quoted(['A', 'B'])]).toEqual(['A、B 和 C', '“A”和“B”']);
  expect(f.sentences('任务已停止。', '请重试。')).toBe('任务已停止。请重试。');
});
