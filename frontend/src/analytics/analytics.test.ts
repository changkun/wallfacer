import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { ServerConfig } from '../api/types';
import type { SpanStatsResponse, StatsResponse } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { alerts, control, key, openWorkspace, press, Refusal, serve, settle, show, stores, type Answers, type Said } from '../../tests/page';
import AnalyticsTab from './AnalyticsTab.vue';

const usage = (cost_usd: number, input_tokens = 0, count = 1) => ({
  cost_usd, input_tokens, output_tokens: 0, cache_read_tokens: 0, cache_creation_tokens: 0, count,
});
const day = (date: string, cost_usd: number) => ({ date, cost_usd, input_tokens: 0, output_tokens: 0 });
const DAYS = [day('2026-12-24', 1.5), day('2026-12-25', 0.5)];
const round = (timestamp: string, cost_usd: number) => ({ timestamp, cost_usd, tokens: 0 });
const SPENDING: StatsResponse = {
  total_cost_usd: 2, total_input_tokens: 3_000, total_output_tokens: 1_234_567,
  total_cache_tokens: 560_000, total_cache_read_tokens: 235_000, total_cache_creation_tokens: 325_000, task_count: 5, period_days: 30,
  by_status: { done: usage(1.25, 2_000, 1), backlog: usage(0, 0, 3), unattributed: usage(0.75, 1_000, 0) },
  by_activity: { implementation: usage(1), 'oversight-test': usage(0.25), unattributed: usage(0.75) },
  by_workspace: { '/home/me/dev/shop': usage(1.25), unattributed: usage(0.75) },
  by_failure_category: { agent_error: usage(0.25) },
  top_tasks: [{ id: 'task-1', title: 'Add a cart', status: 'done', cost_usd: 1.25 }, { id: 'task-2', title: 'Never ran', status: 'backlog', cost_usd: 0 }],
  daily_usage: DAYS,
  agent_sessions: {
    abc: { label: 'shop', paths: ['/home/me/dev/shop'], usage: usage(0.75, 0, 2), round_count: 2, timeline: [round('2026-12-24T10:00:00Z', 0.5), round('2026-12-25T10:00:00Z', 0.25)] },
    '9f8e7d': { label: 'unused', paths: ['/home/me/dev/unused'], usage: usage(0, 0, 0), round_count: 0, timeline: [] },
    '1a2b3c': { label: 'site', paths: ['/home/me/dev/site'], usage: usage(0.2), round_count: 1, timeline: [round('2026-12-25T10:00:00Z', 0.2)] },
  },
};
const NOTHING: StatsResponse = {
  ...SPENDING, total_cost_usd: 0, total_input_tokens: 0, total_output_tokens: 0, total_cache_tokens: 0, total_cache_read_tokens: 0, total_cache_creation_tokens: 0, task_count: 0,
  by_status: {}, by_activity: {}, by_workspace: {}, by_failure_category: {}, top_tasks: [], agent_sessions: {}, daily_usage: DAYS.map((d) => ({ ...d, cost_usd: 0 })),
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

it('has rows that add up to the total in each table of costs', async () => {
  await open();
  for (const title of ['By kind of work', 'By status of the task', 'By folder']) {
    const rows = rowsOf(title);
    const cost = (row: string[]) => Number(row[1].slice(1));
    expect(rows.at(-1)![0]).toBe('Total');
    expect(rows.slice(0, -1).reduce((sum, r) => sum + cost(r), 0)).toBeCloseTo(cost(rows.at(-1)!), 4);
  }
});

it('names the rows in words and leaves out those without use', async () => {
  await open();
  expect(rowsOf('By kind of work').map((r) => r[0])).toEqual(['Implementation', 'Summary of the test', 'Not recorded', 'Total']);
  expect(rowsOf('By status of the task').map((r) => r[0])).toEqual(['Done', 'Chats', 'Total']);
  expect(rowsOf('By folder').map((r) => r[0])).toEqual(['shop', 'No folder', 'Total']);
  expect(rowsOf('Why tasks failed')).toEqual([['The agent reported an error', '1', '$0.25']]);
  expect(rowsOf('Most expensive tasks')).toEqual([['Add a cart', 'Done', '$1.25']]);
  expect(control('Add a cart').getAttribute('href')).toContain('task=task-1');
});

it('tells what was read from the cache from what was written to it', async () => {
  await open();
  expect(tiles()).toMatchObject({ 'Cache read': '235k', 'Cache written': '325k', 'Output tokens': '1.2M' });
});

it('has a row for the chats of each workspace that had any, and shows no key', async () => {
  await open();
  expect(rowsOf('Chats').map((r) => [r[0], r[1], r[6]])).toEqual([['shop', '$0.75', '2'], ['site', '$0.20', '1']]);
  expect(words()).not.toMatch(/9f8e7d|1a2b3c/);
});

it('has one period for the page, which starts as set and stays in the address', async () => {
  const { server, router } = await open('/settings?tab=analytics', {}, 90);
  expect(control('Period').textContent).toContain('Last 90 days');
  await press('Period');
  await press('Last 7 days');
  expect(router.currentRoute.value.query.days).toBe('7');
  await press('Time');
  expect(router.currentRoute.value.query).toEqual({ tab: 'analytics', days: '7', view: 'time' });
  expect(server.calls.map((c) => [c.call, c.query.days])).toEqual([['GET /stats', '90'], ['GET /stats', '7'], ['GET /debug/spans', '7']]);
  expect(control('Period').textContent).toContain('Last 7 days');
});

it('says that the days of all time are only the last 30', async () => {
  await open('/settings?tab=analytics&days=0');
  expect(card('Cost per day, last 30 days')).toBeTruthy();
});

it('shows the value of a day with the arrow keys and on hover, and all of them in a table', async () => {
  await open();
  const chart = card('Cost per day').querySelector<HTMLElement>('[tabindex="0"]')!;
  chart.focus();
  await settle();
  expect(words(chart)).toBe('Dec 25 $0.50');
  await key(chart, 'ArrowLeft');
  expect(words(chart)).toBe('Dec 24 $1.50');
  await key(chart, 'ArrowLeft');
  expect(words(chart)).toBe('Dec 24 $1.50');
  expect(rowsOf('Cost per day')).toEqual([['Dec 24', '$1.50'], ['Dec 25', '$0.50']]);
});

it('says so when nothing was spent, and leads to all time', async () => {
  await open('/settings?tab=analytics', { 'GET /stats': (_: unknown, url: URL) => (url.searchParams.get('days') === '0' ? SPENDING : NOTHING) });
  expect(words()).toContain('No spend in this period.');
  expect(document.querySelector('table')).toBeNull();
  await press('Show all time');
  expect(card('By folder')).toBeTruthy();
});

it('says that loading failed, and tries again', async () => {
  let down = true;
  await open('/settings?tab=analytics', { 'GET /stats': () => (down ? new Refusal(500, 'The data folder cannot be read.') : SPENDING) });
  expect(alerts()[0]).toContain('The costs could not be loaded. The data folder cannot be read.');
  expect(document.querySelector('table')).toBeNull();
  down = false;
  await press('Try again');
  expect(card('By folder')).toBeTruthy();
});

it('writes times in one way, and names the steps in the order of a task', async () => {
  await open('/settings?tab=analytics&view=time');
  expect(rowsOf('Steps of a task').map((r) => r.slice(0, 5))).toEqual([
    ['Run of the agent', '2', '1m 5s', '1m 5s', '1m 5s'], ['Commit', '2', '1.5s', '1.5s', '1.5s'], ['Another step', '2', '10ms', '10ms', '10ms'],
  ]);
  expect(tiles()).toMatchObject({ 'Done of all ended': '67%', 'Median time': '1m 5s', '95% within': 'Not known' });
});

it('takes the numbers of the last period away when those of the next cannot be loaded', async () => {
  await open('/settings?tab=analytics&days=30', { 'GET /stats': (_: unknown, url: URL) => (url.searchParams.get('days') === '7' ? new Refusal(500, 'No answer.') : SPENDING) });
  expect(card('By folder')).toBeTruthy();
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
  answer = { ...SPENDING, task_count: 77 };
  await press('Try again');
  expect(tiles().Tasks).toBe('77');
});

it('says what is missing while no workspace is open', async () => {
  const server = serve({});
  const pinia = stores();
  useOpenWorkspaceStore().state = null;
  await show(AnalyticsTab, { pinia, at: '/settings?tab=analytics' });
  expect(words()).toBe('Open a workspace to see what its agents cost.');
  expect(server.calls).toEqual([]);
});
