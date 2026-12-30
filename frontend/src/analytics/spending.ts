// The rows of the cost tables.
import type { StatsResponse, UsageStat } from '../api/types.gen';
import { t } from '../i18n';
import { ACTIVITY, FAILURE, labelOf, TASK_STATUS } from '../lib/labels';
import { cost, count } from '../lib/format';
import type { FigureRow } from './FigureTable.vue';

/** The row for what no activity, folder or status accounts for. */
const UNATTRIBUTED = 'unattributed';

export const USAGE_COLUMNS = [t('Cost'), t('Input'), t('Output', { as: 'tokens' }), t('Cache read'), t('Cache written')];

export const CHAT_COLUMNS = [...USAGE_COLUMNS, t('Rounds'), t('Trend')];

export const usageCells = (u: UsageStat): string[] => [
  cost(u.cost_usd), count(u.input_tokens), count(u.output_tokens), count(u.cache_read_tokens), count(u.cache_creation_tokens),
];

export const totalOf = (s: StatsResponse): UsageStat => ({
  cost_usd: s.total_cost_usd, input_tokens: s.total_input_tokens, output_tokens: s.total_output_tokens,
  cache_read_tokens: s.total_cache_read_tokens, cache_creation_tokens: s.total_cache_creation_tokens, count: s.task_count,
});

export const usedNothing = (u: UsageStat) => !(u.cost_usd || u.input_tokens || u.output_tokens || u.cache_read_tokens || u.cache_creation_tokens);

function rows(of: Record<string, UsageStat>, row: (key: string, u: UsageStat) => Omit<FigureRow, 'key' | 'cells'>): FigureRow[] {
  return Object.entries(of)
    .filter(([, u]) => !usedNothing(u))
    .sort(([a, x], [b, y]) => Number(a === UNATTRIBUTED) - Number(b === UNATTRIBUTED) || y.cost_usd - x.cost_usd)
    .map(([key, u]) => ({ key, cells: usageCells(u), ...row(key, u) }));
}

export const byWork = (s: StatsResponse) => rows(s.by_activity, (key) => (key === UNATTRIBUTED
  ? { name: t('Not recorded'), about: t('Not recorded by earlier versions') }
  : { name: labelOf(ACTIVITY, key) }));

export const byStatus = (s: StatsResponse) => rows(s.by_status, (key) => {
  const status = (TASK_STATUS as Record<string, { label: string; tone: FigureRow['tone'] } | undefined>)[key];
  return key === UNATTRIBUTED ? { name: t('Chats') } : { name: status?.label ?? t('Other'), tone: status?.tone ?? 'neutral' };
});

export const byFolder = (s: StatsResponse) => rows(s.by_workspace, (key) => (key === UNATTRIBUTED
  ? { name: t('No folder'), about: t('Chats, and tasks without a working copy') }
  : { name: key.split('/').filter(Boolean).at(-1) ?? key, about: key }));

export function failures(s: StatsResponse): FigureRow[] {
  return Object.entries(s.by_failure_category)
    .sort(([, x], [, y]) => y.count - x.count)
    .map(([key, u]) => ({ key, name: labelOf(FAILURE, key), cells: [count(u.count), cost(u.cost_usd)] }));
}

export interface ChatRow extends FigureRow { costs: number[] }

/** The chats of each workspace that had any. */
export const chats = (s: StatsResponse): ChatRow[] => Object.entries(s.agent_sessions)
  .filter(([, g]) => g.timeline.length)
  .map(([key, g]) => ({
    key, name: g.label, about: g.paths.join('\n'),
    costs: g.timeline.map((r) => r.cost_usd),
    cells: [...usageCells(g.usage), count(g.usage.count), ''],
  }));
