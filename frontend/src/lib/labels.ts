// The words the console shows for the values the server sends. A screen never
// prints a value itself. Each table must name every value of its type, so the
// type check fails when the server gains one.
import type { Answer, AnswerProblem, BackupFault, CalendarKind, CalendarProblemCode, CommentState, EventFixed, EvidenceKind, FailureCategory, HookMoment, HookOutcome, IssueTracker, LandingProblem, LandingStep, ModelAccount, PreviewEnd, PreviewPhase, ProductionKind, ProductionProblem, ReleaseRhythm, ReviewFaultState, ReviewMethod, Role, SandboxActivity, SignInFailure, SoundKeep, SpeechBy, SpeechProblem, StepOutcome, TaskStatus } from '../api/types.gen';

export type Tone = 'neutral' | 'run' | 'warn' | 'ok' | 'err' | 'pub';

/**
 * The shape and the color of a state, the same for a task, a spec, a check and a run. "part"
 * is a ring that is closed as far as the work has come. See ui/StateGlyph.vue.
 */
export type Glyph = 'todo' | 'ready' | 'part' | 'run' | 'wait' | 'done' | 'failed' | 'cancelled';

export const GLYPH: Record<Glyph, string> = {
  todo: 'Not started', ready: 'Ready', part: 'Partly done', run: 'Running', wait: 'Waiting', done: 'Done', failed: 'Failed', cancelled: 'Cancelled',
};

/** The color of a state, wherever it is drawn: as its mark, or as a part of a map. */
export const GLYPH_COLOR: Record<Glyph, string> = {
  todo: 'var(--ink-4)', ready: 'var(--ink-3)', part: 'var(--run)', run: 'var(--run)', wait: 'var(--warn)', done: 'var(--ok)', failed: 'var(--err)', cancelled: 'var(--ink-4)',
};

/** Where people keep their issues. */
export const TRACKER: Record<IssueTracker, string> = { github: 'GitHub', linear: 'Linear' };

/** The board calls its column "In progress": it has everything that is under way. A task there is running. */
export const TASK_STATUS: Record<TaskStatus, { label: string; tone: Tone; glyph: Glyph }> = {
  backlog: { label: 'Backlog', tone: 'neutral', glyph: 'todo' },
  in_progress: { label: GLYPH.run, tone: 'run', glyph: 'run' },
  committing: { label: 'Merging', tone: 'run', glyph: 'run' },
  waiting: { label: 'Waiting', tone: 'warn', glyph: 'wait' },
  done: { label: 'Done', tone: 'ok', glyph: 'done' },
  failed: { label: 'Failed', tone: 'err', glyph: 'failed' },
  cancelled: { label: 'Cancelled', tone: 'pub', glyph: 'cancelled' },
};

/** How a turn of an agent has ended. */
export const STEP_OUTCOME: Record<StepOutcome, { label: string; tone: Tone; glyph: Glyph }> = {
  done: { label: 'Done', tone: 'ok', glyph: 'done' },
  passed: { label: 'Passed', tone: 'ok', glyph: 'done' },
  not_passed: { label: 'Not passed', tone: 'warn', glyph: 'wait' },
  failed: { label: 'Failed', tone: 'err', glyph: 'failed' },
  stopped: { label: 'Stopped', tone: 'neutral', glyph: 'cancelled' },
};

/** What an agent shows for a requirement. */
export const EVIDENCE: Record<EvidenceKind, string> = { picture: 'Screenshot', test: 'Test', output: 'Output', none: 'Not checked' };

export const FAILURE: Record<FailureCategory, string> = {
  timeout: 'Timed out',
  budget_exceeded: 'Over budget',
  stopped: 'Stopped',
  silent: 'No response',
  worktree_setup: 'Setup failed',
  hook: 'Hook failed',
  container_crash: 'Agent crashed',
  agent_error: 'Agent error',
  sync_error: 'Sync failed',
  commit_error: 'Commit failed',
  model_credential_missing: 'No model access',
  unknown: 'Unknown reason',
};

/** When a hook runs, in the order of a task. */
export const HOOK_MOMENT: Record<HookMoment, string> = { made: 'After checkout', done: 'Agent done', landing: 'Before merging', landed: 'After merging', released: 'After release' };

/** How a run of a hook has ended. */
export const HOOK_OUTCOME: Record<HookOutcome, string> = { passed: 'Passed', failed: 'Failed', impossible: 'Error', stopped: 'Stopped' };

/** How other agents review the work of a task. */
export const REVIEW_METHOD: Record<ReviewMethod, string> = { one: 'One', consensus: 'Consensus', debate: 'Debate' };

/** What came of a problem that a reviewer has discussed with the agent that did the work. */
export const REVIEW_FAULT_STATE: Record<ReviewFaultState, string> = { agreed: 'Accepted', disputed: 'Disputed', withdrawn: 'Withdrawn' };

/** What is done with accepted work until it is on its branch. */
export const LANDING_STEP: Record<LandingStep, string> = {
  commit: 'Committing',
  base: 'Fetching changes',
  rebase: 'Rebasing',
  check: 'Checking',
  publish: 'Pushing',
  here: 'Merging',
};

/** Why accepted work has not landed, and a person has to decide. */
export const LANDING_PROBLEM: Record<LandingProblem, string> = {
  message: 'No commit message',
  commit: 'Commit rejected',
  conflict: 'Unresolved conflict',
  check: 'Check failed',
  in_the_way: 'Uncommitted changes',
  refused: 'Push rejected',
  host: 'Pull request failed',
  closed: 'Pull request closed',
  merged: 'Partly merged',
  look: 'Needs review',
  resolved: 'Conflict resolved',
  review: 'Needs agent review',
  hooks: 'Hooks to allow',
  changed: 'Changed since approval',
  lost: 'Branch missing',
  other: 'Not merged',
};

/** How far a program of a preview is. */
export const PREVIEW_PHASE: Record<PreviewPhase, string> = {
  preparing: 'Running hooks', starting: 'Starting', running: 'Running', ended: 'Exited',
};

/** Why a program of a preview does not run any more. */
export const PREVIEW_END: Record<PreviewEnd, string> = {
  itself: 'Exited', preparing: 'Hook failed', not_started: 'Could not start', time: 'Stopped after 8 hours',
};

export const ACTIVITY: Record<SandboxActivity, string> = {
  implementation: 'Implementation',
  test: 'Testing',
  testing: 'Testing',
  review: 'Review',
  refinement: 'Task refinement',
  title: 'Title',
  oversight: 'Summary',
  'oversight-test': 'Test summary',
  commit_message: 'Commit message',
  'agent-session': 'Chat',
  hook: 'Checks',
  note: 'Notes',
  'pull-review': 'Pull request reviews',
  'agent-draft': 'Agent drafts',
  'spec-check': 'Spec check',
};

/** What an agent does that works beside the one that does the work itself, which only runs. */
export const DOING: Partial<Record<SandboxActivity, string>> = {
  review: 'Reviewing',
  title: 'Naming',
  oversight: 'Summarizing',
  commit_message: 'Committing',
  hook: 'Checking',
  note: 'Writing',
  'pull-review': 'Reviewing',
  'agent-draft': 'Drafting',
  'spec-check': 'Checking spec',
};

/** Why an agent without tools gave no answer, to follow a sentence that says what is missing. */
export const ANSWER_PROBLEM: Record<AnswerProblem, string> = {
  interrupted: 'Wallfacer was stopped.',
  limit: 'The agent is at its usage limit. Try again later.',
  no_agent: 'The model is not connected. Choose another one in Settings › Models.',
  no_answer: 'The agent did not respond.',
  no_form: 'The response of the agent could not be read.',
  too_long: 'The agent took too long.',
  not_saved: 'It could not be saved. Check the free disk space.',
};

/** Whose models agents run on. */
export const ACCOUNT: Record<ModelAccount, string> = { latere: 'Latere', claude: 'Claude', openai: 'OpenAI', grok: 'Grok Build', others: 'Other providers' };

/** The subscriptions that Claude Code tells of, by the name it has for them. One that is new has none here. */
export const PLAN: Record<string, string | undefined> = { free: 'Free', pro: 'Pro', max: 'Max', team: 'Team', enterprise: 'Enterprise' };

export const ROLE: Record<Role, string> = { owner: 'Owner', member: 'Member' };

/** How somebody answered an invitation. */
export const ANSWER: Record<Answer, string> = { accepted: 'Accepted', declined: 'Declined', tentative: 'Maybe' };

export const SIGN_IN_FAILURE: Record<SignInFailure, string> = {
  declined: 'The sign-in was cancelled.',
  over: 'The sign-in has expired. Start again.',
  failed: 'The sign-in failed. Try again, or contact the administrator of this server.',
  taken: 'This account already belongs to another person.',
};

/** The word for a value that may be newer than this page: never the raw value. */
export function labelOf<K extends string>(table: Record<K, string>, value: string | undefined, otherwise = 'Other'): string {
  return value ? (table as Record<string, string>)[value] ?? otherwise : '';
}

export const PRODUCTION_KIND: Record<ProductionKind, string> = { address: 'URL', sentry: 'Sentry', command: 'Command' };

/** Why a source of errors in production could not be read. */
export const PRODUCTION_PROBLEM: Record<ProductionProblem, string> = {
  no_answer: 'Not reachable from this computer.',
  refused: 'The auth token is no longer valid.',
  not_found: 'The organization or project was not found, or the auth token has no access to it.',
  limited: 'Rate limit reached. Try again later.',
  not_read: 'The response is not a list of errors.',
  failed: 'The command failed.',
  too_slow: 'The command took longer than 30 seconds.',
  no_command: 'The command could not be started.',
};

export const CALENDAR_KIND: Record<CalendarKind, string> = { address: 'iCal URL', mac: 'Apple Calendar', google: 'Google' };

/** Why an event of a calendar that can be written to is not changed here. */
export const EVENT_FIXED: Record<EventFixed, string> = {
  others: 'This event has other participants. Edit it in its calendar, so that they are notified.',
  special: 'Events such as birthdays can only be edited in their calendar.',
};

/** Why the calendars of an account could not be read or connected, and what helps. */
export const CALENDAR_PROBLEM: Record<CalendarProblemCode, string> = {
  unreachable: 'The calendar service did not respond.',
  refused: 'This calendar is no longer available at this URL. Connect its new URL.',
  not_a_calendar: 'There is no calendar at this URL.',
  too_large: 'The calendar is too large.',
  local_network: 'Calendars on the local network are not supported.',
  limited: 'Rate limit reached. Wallfacer tries again later.',
  ended: 'The connection has expired. Connect it again.',
  not_asked: 'macOS has not asked for access yet. Connect it again.',
  not_permitted: 'macOS denied access. Allow it in System Settings › Privacy & Security > Calendars, then connect it again.',
  write_only: 'macOS only allows adding events. Allow full access in System Settings › Privacy & Security > Calendars, then connect it again.',
  no_answer: 'The request timed out.',
  denied: 'Access was denied.',
  bad_app: 'Google does not recognize this app. Check the client ID and secret.',
  api_off: 'The Google Calendar API is off for this app. Turn it on in the Google Cloud console.',
  not_kept: 'The sign-in is missing on this computer. Remove the calendar and connect it again.',
  failed: 'Something went wrong. See the server log.',
};

/** Why a recording was not transcribed, or cannot be. */
export const SPEECH_PROBLEM: Record<SpeechProblem, string> = {
  nobody: 'Transcription is off.',
  no_program: 'whisper-cli was not found on this computer.',
  no_model: 'No model is selected for whisper-cli, or its file is missing.',
  no_address: 'The transcription service has no URL.',
  unreachable: 'The service did not respond.',
  refused: 'The service rejected the key.',
  not_there: 'The address or the model was not found.',
  limited: 'Rate limit reached, or the account has no credit left.',
  unfit: 'The service rejected the audio. Check the model.',
  too_long: 'The transcription took too long.',
  silent: 'No speech was detected.',
  failed: 'The transcription failed. See the server log.',
};

/** What transcribes recordings. */
export const SPEECH_BY: Record<SpeechBy, string> = { nobody: 'Off', program: 'This computer', service: 'Service' };

/** Why there is no backup. */
export const BACKUP_FAULT: Record<BackupFault, string> = {
  gone: 'The folder is missing. Connect its disk or choose another folder.',
  denied: 'Wallfacer has no permission to write to the folder.',
  full: 'The disk is full.',
  failed: 'See the server log.',
};

/** When releases are made by themselves: with each merge, once a day, or once a week. */
export const RHYTHM: Record<ReleaseRhythm, string> = { off: 'Off', merge: 'Merge', day: 'Daily', week: 'Weekly' };

/** How long the sound of a note stays. */
export const SOUND_KEEP: Record<SoundKeep, string> = { not: 'Until transcribed', week: '7 days', month: '30 days', note: 'Until deleted' };

/** How far a comment on a line has come. Of one that was answered, the answer says it. */
export const COMMENT_STATE: Record<CommentState, string> = {
  open: 'Not sent',
  given: 'Sent',
  answered: 'Answered',
  resolved: 'Resolved',
};
