// The words the console shows for the values the server sends. A screen never
// prints a value itself. Each table must name every value of its type, so the
// type check fails when the server gains one.
import type { FailureCategory, HarnessID, SandboxActivity, TaskStatus } from '../api/types.gen';

export type Tone = 'neutral' | 'run' | 'warn' | 'ok' | 'err' | 'pub';

export const TASK_STATUS: Record<TaskStatus, { label: string; tone: Tone }> = {
  backlog: { label: 'Backlog', tone: 'neutral' },
  in_progress: { label: 'In progress', tone: 'run' },
  committing: { label: 'Committing', tone: 'run' },
  waiting: { label: 'Waiting', tone: 'warn' },
  done: { label: 'Done', tone: 'ok' },
  failed: { label: 'Failed', tone: 'err' },
  cancelled: { label: 'Cancelled', tone: 'pub' },
};

export const FAILURE: Record<FailureCategory, string> = {
  timeout: 'Ran out of time',
  budget_exceeded: 'Budget used up',
  worktree_setup: 'The working copy could not be set up',
  container_crash: 'The agent stopped unexpectedly',
  agent_error: 'The agent reported an error',
  sync_error: 'Could not be brought up to date with the base branch',
  commit_error: 'The changes could not be committed',
  model_credential_missing: 'No access to the model',
  unknown: 'Unknown reason',
};

export const HARNESS: Record<HarnessID, string> = {
  claude: 'Claude Code',
  codex: 'Codex',
  cursor: 'Cursor',
  opencode: 'OpenCode',
  pi: 'Pi',
  topos: 'Topos',
};

export const ACTIVITY: Record<SandboxActivity, string> = {
  implementation: 'Implementation',
  test: 'Testing',
  testing: 'Testing',
  review: 'Review',
  refinement: 'Refining the prompt',
  title: 'Title',
  oversight: 'Summary',
  'oversight-test': 'Summary of the test',
  commit_message: 'Commit message',
  'agent-session': 'Chat',
};

/** The word for a value that may be newer than this page: never the raw value. */
export function labelOf<K extends string>(table: Record<K, string>, value: string | undefined, otherwise = 'Other'): string {
  return value ? (table as Record<string, string>)[value] ?? otherwise : '';
}
