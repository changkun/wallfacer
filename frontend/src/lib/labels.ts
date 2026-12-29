// The words the console shows for the values the server sends. A screen never
// prints a value itself. Each table must name every value of its type, so the
// type check fails when the server gains one.
import type { Answer, AnswerProblem, BackupFault, CalendarKind, CalendarProblemCode, CommentState, EventFixed, FailureCategory, LandingProblem, LandingStep, ModelAccount, PreviewEnd, PreviewPhase, ProductionKind, ProductionProblem, Role, SandboxActivity, SignInFailure, SoundKeep, SpeechBy, SpeechProblem, StepOutcome, TaskStatus } from '../api/types.gen';

export type Tone = 'neutral' | 'run' | 'warn' | 'ok' | 'err' | 'pub';

/**
 * The shape and the color of a state, the same for a task, a spec, a check and a run. "part"
 * is a ring that is closed as far as the work has come. See ui/StateGlyph.vue.
 */
export type Glyph = 'todo' | 'ready' | 'part' | 'run' | 'wait' | 'done' | 'failed' | 'cancelled';

export const GLYPH: Record<Glyph, string> = {
  todo: 'Not begun', ready: 'Ready', part: 'Partly done', run: 'At work', wait: 'Waits for you', done: 'Done', failed: 'Failed', cancelled: 'Cancelled',
};

export const TASK_STATUS: Record<TaskStatus, { label: string; tone: Tone; glyph: Glyph }> = {
  backlog: { label: 'Backlog', tone: 'neutral', glyph: 'todo' },
  in_progress: { label: 'In progress', tone: 'run', glyph: 'run' },
  committing: { label: 'Landing', tone: 'run', glyph: 'run' },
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

export const FAILURE: Record<FailureCategory, string> = {
  timeout: 'Ran out of time',
  budget_exceeded: 'Budget used up',
  silent: 'The agent did not respond',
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
  look: 'Has changes that you look at first',
  review: 'An agent looks at it first',
  lost: 'The branch or the working copy is gone',
  other: 'Did not land',
};

/** How far a program of a preview is. */
export const PREVIEW_PHASE: Record<PreviewPhase, string> = {
  preparing: 'Being prepared', starting: 'Starting', running: 'Running', ended: 'Ended',
};

/** Why a program of a preview does not run any more. */
export const PREVIEW_END: Record<PreviewEnd, string> = {
  itself: 'Ended', preparing: 'The preparation ended', not_started: 'Could not be started', time: 'Stopped after eight hours',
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
  'pull-review': 'Reviews of pull requests',
  'agent-draft': 'Drafts of agents',
};

/** Why an agent without tools gave no answer, to follow a sentence that says what is missing. */
export const ANSWER_PROBLEM: Record<AnswerProblem, string> = {
  interrupted: 'Wallfacer was stopped meanwhile.',
  limit: 'The agent is at its usage limit. Try again later.',
  no_agent: 'The model for this is not ready. Choose another one in Settings > Models.',
  no_answer: 'The agent gave no answer.',
  no_form: 'What the agent answered could not be used.',
  too_long: 'The agent took too long.',
  not_saved: 'It could not be saved. Check that there is room on the disk.',
};

/** Whose models agents run on. */
export const ACCOUNT: Record<ModelAccount, string> = { claude: 'Claude', openai: 'OpenAI', cursor: 'Cursor', others: 'Other providers' };

/** The subscriptions that Claude Code tells of, by the name it has for them. One that is new has none here. */
export const PLAN: Record<string, string | undefined> = { free: 'Free', pro: 'Pro', max: 'Max', team: 'Team', enterprise: 'Enterprise' };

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

export const PRODUCTION_KIND: Record<ProductionKind, string> = { address: 'Address', sentry: 'Sentry', command: 'Command' };

/** Why a source does not say what is wrong in production. */
export const PRODUCTION_PROBLEM: Record<ProductionProblem, string> = {
  no_answer: 'It cannot be reached from this computer.',
  refused: 'The key is not accepted any more.',
  not_found: 'There is no such organization or project, or the key may not see it.',
  limited: 'The service takes no more questions for a while.',
  not_read: 'The answer is not a list of errors.',
  failed: 'The command failed.',
  too_slow: 'The command did not end within 30 seconds.',
  no_command: 'The command could not be started.',
};

export const CALENDAR_KIND: Record<CalendarKind, string> = { address: 'Address', mac: 'Apple Calendar', google: 'Google' };

/** Why an event of a calendar that can be written to is not changed here. */
export const EVENT_FIXED: Record<EventFixed, string> = {
  others: 'This event has other people in it. Change it in its calendar, which lets them know.',
  special: 'This is a special kind of event, such as a birthday. Only its calendar can change it.',
};

/** Why the calendars of an account could not be read or connected, and what helps. */
export const CALENDAR_PROBLEM: Record<CalendarProblemCode, string> = {
  unreachable: 'The calendar service did not answer.',
  refused: 'The service does not give out this calendar any more. Connect its new address.',
  not_a_calendar: 'What the service answered is not a calendar.',
  too_large: 'The calendar is too large to be read.',
  local_network: 'The address leads into the local network, where no calendar is read.',
  limited: 'The service takes no more requests for now. Wallfacer tries again later.',
  ended: 'The connection has ended. Connect it again.',
  not_asked: 'macOS has not asked you yet. Connect it again.',
  not_permitted: 'macOS does not allow it. Change that in System Settings, Privacy & Security, Calendars, then connect it again.',
  write_only: 'macOS allows only to add events. Allow full access in System Settings, Privacy & Security, Calendars, then connect it again.',
  no_answer: 'There was no answer in time.',
  denied: 'The access was not allowed.',
  bad_app: 'Google does not know this app. Check its client ID and its secret.',
  api_off: 'The app may not use the Google Calendar API yet. Switch it on for the app at Google.',
  not_kept: 'What belongs to it is missing on this computer. Remove it and connect it again.',
  failed: 'Something went wrong. The server log has the reason.',
};

/** Why nothing was written down of what somebody said, or cannot be. */
export const SPEECH_PROBLEM: Record<SpeechProblem, string> = {
  nobody: 'Nothing is chosen that writes down what is said.',
  no_program: 'The program whisper-cli is not on this computer, or not where it was.',
  no_model: 'No model is chosen for whisper-cli, or its file is gone.',
  unreachable: 'The service does not answer.',
  refused: 'The service does not accept the key.',
  not_there: 'The service does not know this address or this model.',
  limited: 'The service takes no more for now, or the account is used up.',
  unfit: 'The service does not take the sound. Check the model.',
  too_long: 'It took too long to write it down.',
  silent: 'Nobody was heard.',
  failed: 'It could not be written down. The server log has the reason.',
};

/** Who writes down what is said. */
export const SPEECH_BY: Record<SpeechBy, string> = { nobody: 'Nobody yet', program: 'This computer', service: 'A service' };

/** Why there is no backup. */
export const BACKUP_FAULT: Record<BackupFault, string> = {
  gone: 'The folder is not there. Connect its disk, or choose another one.',
  denied: 'Wallfacer may not write into the folder.',
  full: 'The disk is full.',
  failed: 'The server log has the reason.',
};

/** How long the sound of a note stays. */
export const SOUND_KEEP: Record<SoundKeep, string> = { not: 'Until it is written down', week: '7 days', month: '30 days', note: 'Until I delete it' };

/** How far a comment on a line has come. Of one that was answered, the answer says it. */
export const COMMENT_STATE: Record<CommentState, string> = {
  open: 'Not sent',
  given: 'With the agent',
  answered: 'Answered',
  resolved: 'Resolved',
};
