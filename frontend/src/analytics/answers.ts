// What the server answers about spending and time.
import type { FailureCategory, SandboxActivity, TaskStatus } from '../api/types.gen';

/** The row for what no activity, folder or status accounts for. */
export const UNATTRIBUTED = 'unattributed';
type OrNone<K extends string> = Partial<Record<K | typeof UNATTRIBUTED, Usage>>;

export interface Usage {
  cost_usd: number;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_creation_tokens: number;
  count: number;
}

export interface ChatGroup {
  /** The names of the folders; the key itself for a workspace that is not open. */
  label: string;
  paths: string[] | null;
  usage: Usage;
  timeline: { timestamp: string; cost_usd: number }[];
}

export interface Spending {
  total_cost_usd: number;
  total_input_tokens: number;
  total_output_tokens: number;
  total_cache_read_tokens: number;
  total_cache_creation_tokens: number;
  task_count: number;
  by_status: OrNone<TaskStatus>;
  by_activity: OrNone<SandboxActivity>;
  by_workspace: Record<string, Usage>;
  by_failure_category: Partial<Record<FailureCategory, Usage>>;
  top_tasks: { id: string; title: string; status: TaskStatus; cost_usd: number }[];
  daily_usage: { date: string; cost_usd: number }[];
  agent_sessions: Record<string, ChatGroup>;
}

export interface PhaseTimes {
  count: number;
  sum_ms: number;
  min_ms: number;
  p50_ms: number;
  p95_ms: number;
  p99_ms: number;
  max_ms: number;
}

export interface Times {
  phases: Record<string, PhaseTimes>;
  tasks_scanned: number;
  throughput: {
    total_completed: number;
    total_failed: number;
    success_rate_pct: number;
    avg_execution_s: number;
    median_execution_s: number;
    p95_execution_s: number;
    daily_completions: { date: string; count: number }[];
  };
}
