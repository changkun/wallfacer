// The words the console shows for the values the server sends. A screen never
// prints a value itself. Each table must name every value of its type, so the
// type check fails when the server gains one.
import type { Answer, FailureCategory, HarnessID, LandingProblem, LandingStep, Role, SandboxActivity, SignInFailure, TaskStatus } from '../api/types.gen';

export type Tone = 'neutral' | 'run' | 'warn' | 'ok' | 'err' | 'pub';

export const TASK_STATUS: Record<TaskStatus, { label: string; tone: Tone }> = {
  backlog: { label: 'Backlog', tone: 'neutral' },
  in_progress: { label: 'In progress', tone: 'run' },
  committing: { label: 'Landing', tone: 'run' },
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

/** What is done with accepted work until it is on its branch. */
export const LANDING_STEP: Record<LandingStep, string> = {
  commit: 'Committing',
  base: 'Getting the latest changes',
  rebase: 'Rebasing',
  check: 'Checking',
  publish: 'Pushing',
  here: 'Merging',
};

/** Why accepted work has not landed, and a person has to decide. */
export const LANDING_PROBLEM: Record<LandingProblem, string> = {
  message: 'Needs a commit message',
  commit: 'Git does not take the commit',
  conflict: 'The conflict was not resolved',
  check: 'The check fails',
  in_the_way: 'Your changes are in the way',
  refused: 'The remote refused it',
  host: 'No pull request could be opened',
  closed: 'The pull request was closed',
  merged: 'Merged without the last changes',
  lost: 'The branch or the working copy is gone',
  other: 'Did not land',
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
  note: 'Notes',
};

export const ROLE: Record<Role, string> = { owner: 'Owner', member: 'Member' };

/** What somebody said to an invitation. */
export const ANSWER: Record<Answer, string> = { accepted: 'Comes', declined: 'Does not come', tentative: 'Comes perhaps' };

export const SIGN_IN_FAILURE: Record<SignInFailure, string> = {
  declined: 'The sign-in was cancelled.',
  over: 'This sign-in is no longer valid. Start again.',
  failed: 'The sign-in did not work. Try again. If it goes on, tell whoever runs this server.',
  taken: 'Somebody else already signs in with this account.',
};

/** The word for a value that may be newer than this page: never the raw value. */
export function labelOf<K extends string>(table: Record<K, string>, value: string | undefined, otherwise = 'Other'): string {
  return value ? (table as Record<string, string>)[value] ?? otherwise : '';
}
