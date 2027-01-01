// The words the console shows for the values the server sends. A screen never
// prints a value itself. Each table must name every value of its type, so the
// type check fails when the server gains one.
import type { Answer, AnswerProblem, BackupFault, CalendarKind, CalendarProblemCode, CommentState, EventFixed, EvidenceKind, FailureCategory, HookMoment, HookOutcome, IssueTracker, LandingProblem, LandingStep, ModelAccount, PreviewEnd, PreviewPhase, ProductionKind, ProductionProblem, ReleaseRhythm, ReviewFaultState, ReviewMethod, Role, SandboxActivity, SignInFailure, SoundKeep, SpeechBy, SpeechProblem, StepOutcome, TaskStatus } from '../api/types.gen';
import { t } from '../i18n';

export type Tone = 'neutral' | 'run' | 'warn' | 'ok' | 'err' | 'merged';

/**
 * The shape and the color of a state, the same for a task, a spec, a check and a run. "part"
 * is a ring that is closed as far as the work has come. See ui/StateGlyph.vue.
 */
export type Glyph = 'todo' | 'ready' | 'part' | 'run' | 'wait' | 'done' | 'merged' | 'failed' | 'cancelled';

export const GLYPH: Record<Glyph, string> = {
  todo: t('Not started'), ready: t('Ready'), part: t('Partly done'), run: t('Running'), wait: t('Waiting'), done: t('Done'), merged: t('Merged'), failed: t('Failed'), cancelled: t('Cancelled'),
};

/** The color of a state, wherever it is drawn: as its mark, or as a part of a map. */
export const GLYPH_COLOR: Record<Glyph, string> = {
  todo: 'var(--ink-4)', ready: 'var(--ink-3)', part: 'var(--run)', run: 'var(--run)', wait: 'var(--warn)', done: 'var(--ok)', merged: 'var(--purple)', failed: 'var(--err)', cancelled: 'var(--ink-4)',
};

/** Where people keep their issues. */
export const TRACKER: Record<IssueTracker, string> = { github: 'GitHub', linear: 'Linear' };

/** The board calls its column "In progress": it has everything that is under way. A task there is running. */
export const TASK_STATUS: Record<TaskStatus, { label: string; tone: Tone; glyph: Glyph }> = {
  backlog: { label: t('Backlog'), tone: 'neutral', glyph: 'todo' },
  in_progress: { label: GLYPH.run, tone: 'run', glyph: 'run' },
  committing: { label: t('Merging'), tone: 'run', glyph: 'run' },
  waiting: { label: t('Waiting'), tone: 'warn', glyph: 'wait' },
  done: { label: t('Done'), tone: 'ok', glyph: 'done' },
  failed: { label: t('Failed'), tone: 'err', glyph: 'failed' },
  cancelled: { label: t('Cancelled'), tone: 'neutral', glyph: 'cancelled' },
};

/** What a task is called that is done and whose work is on its branch, and a pull request that was merged. */
export const MERGED: { label: string; tone: Tone; glyph: Glyph } = { label: GLYPH.merged, tone: 'merged', glyph: 'merged' };

/** A routine has no state of its own among the tasks that it starts: it is ready for its next run. */
export const ROUTINE: { label: string; glyph: Glyph } = { label: t('Routine'), glyph: 'ready' };

/** How a turn of an agent has ended. */
export const STEP_OUTCOME: Record<StepOutcome, { label: string; tone: Tone; glyph: Glyph }> = {
  done: { label: t('Done'), tone: 'ok', glyph: 'done' },
  passed: { label: t('Passed'), tone: 'ok', glyph: 'done' },
  not_passed: { label: t('Not passed'), tone: 'warn', glyph: 'wait' },
  failed: { label: t('Failed'), tone: 'err', glyph: 'failed' },
  stopped: { label: t('Stopped'), tone: 'neutral', glyph: 'cancelled' },
};

/** What an agent shows for a requirement. */
export const EVIDENCE: Record<EvidenceKind, string> = { picture: t('Screenshot'), test: t('Test'), output: t('Output'), none: t('Not checked') };

export const FAILURE: Record<FailureCategory, string> = {
  timeout: t('Timed out'),
  budget_exceeded: t('Over budget'),
  stopped: t('Stopped'),
  silent: t('No response'),
  interrupted: t('Interrupted'),
  worktree_setup: t('Setup failed'),
  hook: t('Hook failed'),
  container_crash: t('Agent crashed'),
  agent_error: t('Agent error'),
  sync_error: t('Sync failed'),
  commit_error: t('Commit failed'),
  model_credential_missing: t('No model access'),
  unknown: t('Unknown reason'),
};

/** When a hook runs, in the order of a task. */
export const HOOK_MOMENT: Record<HookMoment, string> = { made: t('After checkout'), done: t('Agent done'), landing: t('Before merging'), landed: t('After merging'), released: t('After release') };

/** How a run of a hook has ended. */
export const HOOK_OUTCOME: Record<HookOutcome, string> = { passed: t('Passed'), failed: t('Failed'), impossible: t('Error'), stopped: t('Stopped') };

/** How other agents review the work of a task. */
export const REVIEW_METHOD: Record<ReviewMethod, string> = { one: t('One'), consensus: t('Consensus'), debate: t('Debate') };

/** What came of a problem that a reviewer has discussed with the agent that did the work. */
export const REVIEW_FAULT_STATE: Record<ReviewFaultState, string> = { agreed: t('Accepted'), disputed: t('Disputed'), withdrawn: t('Withdrawn') };

/** What is done with accepted work until it is on its branch. */
export const LANDING_STEP: Record<LandingStep, string> = {
  commit: t('Committing'),
  base: t('Fetching changes'),
  rebase: t('Rebasing'),
  check: t('Checking'),
  publish: t('Pushing'),
  here: t('Merging'),
};

/** Why accepted work has not landed, and a person has to decide. */
export const LANDING_PROBLEM: Record<LandingProblem, string> = {
  message: t('No commit message'),
  commit: t('Commit rejected'),
  conflict: t('Unresolved conflict'),
  check: t('Check failed'),
  in_the_way: t('Uncommitted changes'),
  refused: t('Push rejected'),
  host: t('Pull request failed'),
  closed: t('Pull request closed'),
  merged: t('Partly merged'),
  look: t('Needs review'),
  resolved: t('Conflict needs review'),
  review: t('Needs agent review'),
  hooks: t('Hooks to allow'),
  changed: t('Changed since approval'),
  lost: t('Branch missing'),
  other: t('Not merged'),
};

/** How far a program of a preview is. */
export const PREVIEW_PHASE: Record<PreviewPhase, string> = {
  preparing: t('Running hooks'), starting: t('Starting'), running: t('Running', { as: 'app' }), ended: t('Exited'),
};

/** Why a program of a preview does not run any more. */
export const PREVIEW_END: Record<PreviewEnd, string> = {
  itself: t('Exited'), preparing: t('Hook failed'), not_started: t('Could not start'), time: t('Stopped after 8 hours'),
};

export const ACTIVITY: Record<SandboxActivity, string> = {
  implementation: t('Implementation'),
  test: t('Testing', { as: 'part' }),
  testing: t('Testing', { as: 'part' }),
  review: t('Review'),
  refinement: t('Task refinement'),
  title: t('Title'),
  oversight: t('Summary'),
  'oversight-test': t('Test summary'),
  commit_message: t('Commit message'),
  'agent-session': t('Chat'),
  hook: t('Checks'),
  note: t('Notes'),
  'pull-review': t('Pull request reviews'),
  'agent-draft': t('Agent drafts'),
  'spec-check': t('Spec check'),
  triage: t('Triage'),
};

/** What an agent does that works beside the one that does the work itself, which only runs. */
export const DOING: Partial<Record<SandboxActivity, string>> = {
  review: t('Reviewing'),
  title: t('Naming'),
  oversight: t('Summarizing'),
  commit_message: t('Committing'),
  hook: t('Checking'),
  note: t('Writing'),
  'pull-review': t('Reviewing'),
  'agent-draft': t('Drafting'),
  'spec-check': t('Checking spec'),
  triage: t('Reading'),
};

/** Why an agent without tools gave no answer, to follow a sentence that says what is missing. */
export const ANSWER_PROBLEM: Record<AnswerProblem, string> = {
  interrupted: t('Wallfacer was stopped.'),
  limit: t('The agent is at its usage limit. Try again later.'),
  no_agent: t('The model is not connected. Choose another one in Settings › Models.'),
  no_answer: t('The agent did not respond.'),
  no_form: t('The response of the agent could not be read.'),
  too_long: t('The agent took too long.'),
  not_saved: t('It could not be saved. Check the free disk space.'),
};

/** Whose models agents run on. */
export const ACCOUNT: Record<ModelAccount, string> = { latere: 'Latere', claude: 'Claude', openai: 'OpenAI', grok: 'Grok Build', others: t('Other providers') };

/** The subscriptions that Claude Code tells of, by the name it has for them. One that is new has none here. */
export const PLAN: Record<string, string | undefined> = { free: 'Free', pro: 'Pro', max: 'Max', team: 'Team', enterprise: 'Enterprise' };

export const ROLE: Record<Role, string> = { owner: t('Owner'), member: t('Member') };

/** How somebody answered an invitation. */
export const ANSWER: Record<Answer, string> = { accepted: t('Accepted'), declined: t('Declined'), tentative: t('Maybe') };

export const SIGN_IN_FAILURE: Record<SignInFailure, string> = {
  declined: t('The sign-in was cancelled.'),
  over: t('The sign-in has expired. Start again.'),
  failed: t('The sign-in failed. Try again, or contact the administrator of this server.'),
  taken: t('This account already belongs to another person.'),
};

/** The word for a value that may be newer than this page: never the raw value. */
export function labelOf<K extends string>(table: Record<K, string>, value: string | undefined, otherwise = t('Other')): string {
  return value ? (table as Record<string, string>)[value] ?? otherwise : '';
}

export const PRODUCTION_KIND: Record<ProductionKind, string> = { address: t('URL'), sentry: 'Sentry', command: t('Command') };

/** Why a source of errors in production could not be read. */
export const PRODUCTION_PROBLEM: Record<ProductionProblem, string> = {
  no_answer: t('Not reachable from this computer.'),
  refused: t('The auth token is no longer valid.'),
  not_found: t('The organization or project was not found, or the auth token has no access to it.'),
  limited: t('Rate limit reached. Try again later.'),
  not_read: t('The response is not a list of errors.'),
  failed: t('The command failed.'),
  too_slow: t('The command took longer than 30 seconds.'),
  no_command: t('The command could not be started.'),
};

export const CALENDAR_KIND: Record<CalendarKind, string> = { address: t('iCal URL'), mac: t('Apple Calendar'), google: 'Google' };

/** Why an event of a calendar that can be written to is not changed here. */
export const EVENT_FIXED: Record<EventFixed, string> = {
  others: t('This event has other participants. Edit it in its calendar, so that they are notified.'),
  special: t('Events such as birthdays can only be edited in their calendar.'),
};

/** Why the calendars of an account could not be read or connected, and what helps. */
export const CALENDAR_PROBLEM: Record<CalendarProblemCode, string> = {
  unreachable: t('The calendar service did not respond.'),
  refused: t('This calendar is no longer available at this URL. Connect its new URL.'),
  not_a_calendar: t('There is no calendar at this URL.'),
  too_large: t('The calendar is too large.'),
  local_network: t('Calendars on the local network are not supported.'),
  limited: t('Rate limit reached. Wallfacer tries again later.'),
  ended: t('The connection has expired. Connect it again.'),
  not_asked: t('macOS has not asked for access yet. Connect it again.'),
  not_permitted: t('macOS denied access. Allow it in System Settings › Privacy & Security › Calendars, then connect it again.'),
  write_only: t('macOS only allows adding events. Allow full access in System Settings › Privacy & Security › Calendars, then connect it again.'),
  no_answer: t('The request timed out.'),
  denied: t('Access was denied.'),
  bad_app: t('Google does not recognize this app. Check the client ID and secret.'),
  api_off: t('The Google Calendar API is off for this app. Turn it on in the Google Cloud console.'),
  not_kept: t('The sign-in is missing on this computer. Remove the calendar and connect it again.'),
  failed: t('Something went wrong. See the server log.'),
};

/** Why a recording was not transcribed, or cannot be. */
export const SPEECH_PROBLEM: Record<SpeechProblem, string> = {
  nobody: t('Transcription is off.'),
  no_program: t('whisper-cli was not found on this computer.'),
  no_model: t('No model is selected for whisper-cli, or its file is missing.'),
  no_address: t('The transcription service has no URL.'),
  unreachable: t('The service did not respond.'),
  refused: t('The service rejected the key.'),
  not_there: t('The address or the model was not found.'),
  limited: t('Rate limit reached, or the account has no credit left.'),
  unfit: t('The service rejected the audio. Check the model.'),
  too_long: t('The transcription took too long.'),
  silent: t('No speech was detected.'),
  failed: t('The transcription failed. See the server log.'),
};

/** What transcribes recordings. */
export const SPEECH_BY: Record<SpeechBy, string> = { nobody: t('Off'), program: t('This computer'), service: t('Service') };

/** Why there is no backup. */
export const BACKUP_FAULT: Record<BackupFault, string> = {
  gone: t('The folder is missing. Connect its disk or choose another folder.'),
  denied: t('Wallfacer has no permission to write to the folder.'),
  full: t('The disk is full.'),
  failed: t('See the server log.'),
};

/** When releases are made by themselves: with each merge, once a day, or once a week. */
export const RHYTHM: Record<ReleaseRhythm, string> = { off: t('Off'), merge: t('Merge'), day: t('Daily'), week: t('Weekly') };

/** How long the sound of a note stays. */
export const SOUND_KEEP: Record<SoundKeep, string> = { not: t('Until transcribed'), week: t('7 days'), month: t('30 days'), note: t('Until deleted') };

/** How far a comment on a line has come. Of one that was answered, the answer says it. */
export const COMMENT_STATE: Record<CommentState, string> = {
  open: t('Not sent'),
  given: t('Sent'),
  answered: t('Answered'),
  resolved: t('Resolved'),
};
