import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { ServerConfig } from '../api/types';
import type { SpanStatsResponse, StatsResponse } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { alerts, control, key, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, type Answers, type Said } from '../../tests/page';
import AnalyticsTab from './AnalyticsTab.vue';

const usage = (cost_usd: number, input_tokens = 0, count = 1) => ({
  cost_usd, input_tokens, output_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 0, count,
});
const day = (date: string, by_outcome: Record<string, number>) => ({
  date, cost_usd: Object.values(by_outcome).reduce((a, b) => a + b, 0), input_tokens: 0, output_tokens: 0, by_outcome,
});
const DAYS = [day('2026-12-24', { merged: 1, failed: 0.25, other: 0.25 }), day('2026-12-25', { other: 0.5 })];
const round = (timestamp: string, cost_usd: number) => ({ timestamp, cost_usd, tokens: 0 });
const SPENDING: StatsResponse = {
  total_cost_usd: 2, total_input_tokens: 3_000, total_output_tokens: 1_234_567,
  total_cache_tokens: 560_000, total_cache_read_tokens: 235_000, total_cache_creation_tokens: 325_000, task_count: 5, period_days: 30,
  by_status: { done: usage(1.25, 2_000, 1), backlog: usage(0, 0, 3), unattributed: usage(0.75, 1_000, 0) },
  by_activity: { implementation: usage(1), 'oversight-test': usage(0.25), unattributed: usage(0.75) },
  by_outcome: { merged: usage(1, 0, 3), failed: usage(0.25, 0, 1), other: usage(0.75, 0, 2) },
  by_workspace: { '/home/me/dev/shop': usage(1.25), unattributed: usage(0.75) },
  by_failure_category: { agent_error: usage(0.25) },
  top_tasks: [{ id: 'task-1', title: 'Add a cart', status: 'done', cost_usd: 1.25 }, { id: 'task-2', title: 'Never ran', status: 'backlog', cost_usd: 0 }],
  in_vain: [{ id: 'task-3', title: 'Rewrite the parser', status: 'failed', cost_usd: 0.25 }],
  daily_usage: DAYS,
  agent_sessions: {
    abc: { label: 'shop', paths: ['/home/me/dev/shop'], usage: usage(0.75, 0, 2), timeline: [round('2026-12-24T10:00:00Z', 0.5), round('2026-12-25T10:00:00Z', 0.25)] },
    '9f8e7d': { label: 'unused', paths: ['/home/me/dev/unused'], usage: usage(0, 0, 0), timeline: [] },
    '1a2b3c': { label: 'site', paths: ['/home/me/dev/site'], usage: usage(0.2), timeline: [round('2026-12-25T10:00:00Z', 0.2)] },
  },
};
const NOTHING: StatsResponse = {
  ...SPENDING, total_cost_usd: 0, total_input_tokens: 0, total_output_tokens: 0, total_cache_tokens: 0, total_cache_read_tokens: 0, total_cache_creation_tokens: 0, task_count: 0,
  by_status: {}, by_activity: {}, by_workspace: {}, by_outcome: {}, in_vain: [], by_failure_category: {}, top_tasks: [], agent_sessions: {}, daily_usage: DAYS.map((d) => ({ ...d, cost_usd: 0, by_outcome: {} })),
};
const phase = (ms: number) => ({ count: 2, sum_ms: ms * 2, min_ms: ms, p50_ms: ms, p95_ms: ms, p99_ms: ms, max_ms: ms });
const TIMES: SpanStatsResponse = {
  phases: { commit: phase(1500), container_run: phase(65_600), newer_step: phase(10) }, tasks_scanned: 3, spans_total: 6,
  throughput: { total_completed: 2, total_failed: 1, success_rate_pct: 66.67, avg_execution_s: 100, median_execution_s: 65, p95_execution_s: 0, daily_completions: [{ date: '2026-12-25', count: 2 }] },
};

async function open<Call extends string>(at = '/settings?tab=analytics', answers?: Answers<Call>, period = 30) {
  const server = serve({ 'GET /stats': SPENDING, 'GET /debug/spans': TIMES }, answers);
  const pinia = stores();
  useConfigStore().server = { agent_session_window_days: period } as ServerConfig;
  return { ...(await show(AnalyticsTab, { pinia, at })), server };
}
const card = (title: string) => document.querySelector<HTMLElement>(`section[aria-label="${title}"]`)!;
const rowsOf = (title: string) => [...card(title).querySelectorAll('tbody tr, tfoot tr')].map((tr) => [...tr.children].map((c) => c.textContent!.trim()));
const words = (el: Element = document.body) => el.textContent!.replace(/\s+/g, ' ').trim();
const tiles = () => Object.fromEntries([...document.querySelectorAll('dl > div')].map((t) => [t.querySelector('dt')!.textContent, t.querySelector('dd')!.textContent]));

beforeEach(() => vi.useFakeTimers({ now: new Date(2026, 11, 25, 12), toFake: ['Date'] }));
afterEach(() => vi.useRealTimers());

it('begins with what the money brought', async () => {
  const { server } = await open();
  expect(document.querySelector('h2')!.textContent).toBe('$2.00 for 4 tasks');
  expect(tiles()).toEqual({ Merged: '3$1.00', Failed: '1$0.25', Other: '$0.75' });
  expect(textsIn(card('No result'))).toBe('No result Rewrite the parser Failed $0.25');
  expect(control(/^Rewrite the parser/).getAttribute('href')).toContain('task=task-3');
  // The tokens and the times are behind the details, and the times are asked for only then.
  expect(card('By activity')).toBeNull();
  expect(server.calls.map((c) => c.call)).toEqual(['GET /stats']);
  await press('Details');
  expect(card('By activity')).toBeTruthy();
  expect(card('Steps')).toBeTruthy();
  await press('Details');
  expect(card('By activity')).toBeNull();
});

it('names no tasks where only chats cost something, and no list without a task in vain', async () => {
  await open('/settings?tab=analytics', { 'GET /stats': { ...SPENDING, by_outcome: { other: usage(2) }, in_vain: [] } });
  expect(document.querySelector('h2')!.textContent).toBe('$2.00');
  expect(card('No result')).toBeNull();
});

it('has bars that are made of what became of the work', async () => {
  await open();
  const bars = [...card('Daily cost').querySelectorAll('.chart-bar')].map((b) => [...b.children].map((p) => (p as HTMLElement).style.flexGrow));
  expect(bars).toEqual([['1', '0.25', '0.25'], ['0.5']]);
});

it.each([[640, 6], [360, 3], [270, 2], [60, 1]])('writes as many days below the bars as have room in %dpx', async (width, most) => {
  const wide = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(width);
  const month = Array.from({ length: 30 }, (_, i) => day(`2026-11-${String(i + 1).padStart(2, '0')}`, { merged: 1 }));
  await open('/settings?tab=analytics', { 'GET /stats': { ...SPENDING, daily_usage: month } });
  const named = [...card('Daily cost').querySelectorAll('.chart-days > span')].map((d) => d.textContent).filter(Boolean);
  wide.mockRestore();
  expect(named.length).toBeLessThanOrEqual(most);
  expect(named.length).toBeGreaterThanOrEqual(Math.min(most, 2));
  expect(named.at(-1)).toBe('Nov 30');
});

it('has rows that add up to the total in each table of costs', async () => {
  await open('/settings?tab=analytics&view=details');
  for (const title of ['By activity', 'By status', 'By folder']) {
    const rows = rowsOf(title);
    const cost = (row: string[]) => Number(row[1].slice(1));
    expect(rows.at(-1)![0]).toBe('Total');
    expect(rows.slice(0, -1).reduce((sum, r) => sum + cost(r), 0)).toBeCloseTo(cost(rows.at(-1)!), 4);
  }
});

it('names the rows in words and leaves out those without use', async () => {
  await open('/settings?tab=analytics&view=details');
  expect(rowsOf('By activity').map((r) => r[0])).toEqual(['Implementation', 'Test summary', 'Not recorded', 'Total']);
  expect(rowsOf('By status').map((r) => r[0])).toEqual(['Done', 'Chats', 'Total']);
  expect(rowsOf('By folder').map((r) => r[0])).toEqual(['shop', 'No folder', 'Total']);
  expect(rowsOf('Failures')).toEqual([['Agent error', '1', '$0.25']]);
  expect(rowsOf('Top tasks')).toEqual([['Add a cart', 'Done', '$1.25']]);
  expect(control('Add a cart').getAttribute('href')).toContain('task=task-1');
});

it('tells what was read from the cache from what was written to it', async () => {
  await open('/settings?tab=analytics&view=details');
  expect(tiles()).toMatchObject({ 'Cache read': '235k', 'Cache written': '325k', Output: '1.2M' });
});

it('has a row for the chats of each workspace that had any, and shows no key', async () => {
  await open('/settings?tab=analytics&view=details');
  expect(rowsOf('Chats').map((r) => [r[0], r[1], r[6]])).toEqual([['shop', '$0.75', '2'], ['site', '$0.20', '1']]);
  expect(words()).not.toMatch(/9f8e7d|1a2b3c/);
});

it('has one period for the page, which starts as set and stays in the address', async () => {
  const { server, router } = await open('/settings?tab=analytics', {}, 90);
  expect(control('Period').textContent).toContain('Last 90 days');
  await press('Period');
  await press('Last 7 days');
  expect(router.currentRoute.value.query.days).toBe('7');
  await press('Details');
  expect(router.currentRoute.value.query).toEqual({ tab: 'analytics', days: '7', view: 'details' });
  expect(server.calls.map((c) => [c.call, c.query.days])).toEqual([['GET /stats', '90'], ['GET /stats', '7'], ['GET /debug/spans', '7']]);
  expect(control('Period').textContent).toContain('Last 7 days');
});

it('says that the days of all time are only the last 30', async () => {
  await open('/settings?tab=analytics&days=0');
  expect(card('Daily cost, last 30 days')).toBeTruthy();
});

it('shows the value of a day with the arrow keys and on hover, and all of them in a table', async () => {
  await open();
  const chart = card('Daily cost').querySelector<HTMLElement>('[tabindex="0"]')!;
  chart.focus();
  await settle();
  expect(textsIn(chart)).toBe('Dec 25 $0.50 Other $0.50');
  await key(chart, 'ArrowLeft');
  expect(textsIn(chart)).toBe('Dec 24 $1.50 Merged $1.00 Failed $0.25 Other $0.25');
  await key(chart, 'ArrowLeft');
  expect(textsIn(chart)).toContain('Dec 24');
  expect(rowsOf('Daily cost')).toEqual([['Dec 24', '$1.50', '$1.00', '$0', '$0', '$0.25', '$0', '$0.25'], ['Dec 25', '$0.50', '$0', '$0', '$0', '$0', '$0', '$0.50']]);
});

it('says so when nothing was spent, and leads to all time', async () => {
  await open('/settings?tab=analytics', { 'GET /stats': (_: unknown, url: URL) => (url.searchParams.get('days') === '0' ? SPENDING : NOTHING) });
  expect(words()).toContain('No spend in this period.');
  expect(document.querySelector('table')).toBeNull();
  await press('All time');
  expect(card('Daily cost, last 30 days')).toBeTruthy();
});

it('says that loading failed, and tries again', async () => {
  let down = true;
  await open('/settings?tab=analytics', { 'GET /stats': () => (down ? new Refusal(500, 'The data folder cannot be read.') : SPENDING) });
  expect(alerts()[0]).toContain('The costs could not be loaded. The data folder cannot be read.');
  expect(document.querySelector('table')).toBeNull();
  down = false;
  await press('Retry');
  expect(card('Daily cost')).toBeTruthy();
});

it('writes times in one way, also at the earlier address of the times, and names the steps in the order of a task', async () => {
  await open('/settings?tab=analytics&view=time');
  expect(rowsOf('Steps').map((r) => r.slice(0, 5))).toEqual([
    ['Process', '2', '1m 5s', '1m 5s', '1m 5s'], ['Commit', '2', '1.5s', '1.5s', '1.5s'], ['Other', '2', '10ms', '10ms', '10ms'],
  ]);
  expect(tiles()).toMatchObject({ Success: '67%', Median: '1m 5s', '95th percentile': '–' });
});

it('takes the numbers of the last period away when those of the next cannot be loaded', async () => {
  await open('/settings?tab=analytics&days=30', { 'GET /stats': (_: unknown, url: URL) => (url.searchParams.get('days') === '7' ? new Refusal(500, 'No answer.') : SPENDING) });
  expect(card('Daily cost')).toBeTruthy();
  await press('Period');
  await press('Last 7 days');
  expect(alerts()[0]).toContain('The costs could not be loaded.');
  expect(document.querySelector('table')).toBeNull();
});

it('shows the numbers of the workspace that is open', async () => {
  let answer: Said<'GET /stats'> = SPENDING;
  await open('/settings?tab=analytics', { 'GET /stats': () => answer });
  answer = new Refusal(500, 'No answer.');
  openWorkspace('two');
  await settle();
  expect(document.querySelector('table')).toBeNull();
  answer = { ...SPENDING, by_outcome: { merged: usage(2, 0, 77) } };
  await press('Retry');
  expect(document.querySelector('h2')!.textContent).toBe('$2.00 for 77 tasks');
});
