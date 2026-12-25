// The one fact that a row of the shipping page tells: what holds the work up, or
// how far it is. The first that is true counts, so the order is the message.
import type { CheckCounts, CheckState, LandingStep, MergeWay, ShippingComing, ShippingDeployment, ShippingPage, ShippingProblem, ShippingPull, ShippingRepository, WorkflowRun } from '../api/types.gen';
import type { Full } from '../api/types';
import { duration, plural } from '../lib/format';

export type Page = Full<ShippingPage>;
export type Repository = Full<ShippingRepository>;
export type Coming = Full<ShippingComing>;

/** The dot in front of a row. "none" is an empty ring: nothing has happened yet. */
export type Dot = 'ok' | 'err' | 'run' | 'warn' | 'none';
export interface Fact { dot: Dot; text: string }

export const CHECK: Record<CheckState, Fact> = {
  passed: { dot: 'ok', text: 'Passed' },
  failed: { dot: 'err', text: 'Failed' },
  running: { dot: 'run', text: 'Running' },
  no_result: { dot: 'none', text: 'No result' },
};

const STEP: Record<LandingStep, string> = {
  commit: 'Is committed',
  base: 'Gets the latest changes',
  rebase: 'Is put on top of the latest changes',
  check: 'Is checked here',
  publish: 'Is sent',
  here: 'Is merged here',
};

export const PROBLEM: Record<ShippingProblem, string> = {
  not_connected: 'Connect GitHub to see checks and pull requests.',
  connection_ended: 'GitHub ended the connection. Connect again to see checks and pull requests.',
  no_access: 'The connection to GitHub has no access to this repository.',
  limited: 'GitHub takes no more questions for a while. This is what it said last.',
  no_answer: 'GitHub does not answer. This is what it said last.',
  not_read: 'Git could not read a repository, so this is not all of it.',
};

/** "1st", "2nd", "13th" */
export function nth(n: number): string {
  const ending = { one: 'st', two: 'nd', few: 'rd', other: 'th', zero: 'th', many: 'th' }[new Intl.PluralRules('en', { type: 'ordinal' }).select(n)];
  return `${n}${ending}`;
}

const all = (c: CheckCounts) => c.passed + c.failed + c.running + c.no_result;

/** "Anna", "Anna and Bob", "Anna and 2 others" */
export function people(names: string[]): string {
  if (names.length < 3) return names.join(' and ');
  return `${names[0]} and ${names.length - 1} others`;
}

/** ", about 6 min", or nothing when GitHub does not say how long it takes. */
export const queueLeft = (seconds: number) => (seconds ? `, about ${duration(Math.max(1, Math.round(seconds / 60)) * 60_000)}` : '');
export const askedText = (pull: Full<ShippingPull>) => (pull.asked_by.length ? `${people(pull.asked_by)} asked for changes` : 'Changes are asked for');

function ofPull(pull: Full<ShippingPull>, branch: string): Fact {
  const { checks } = pull;
  if (pull.queue) {
    return pull.queue.fails ? { dot: 'err', text: 'Failed in the merge queue' }
      : { dot: 'run', text: `${nth(pull.queue.position)} in the merge queue${queueLeft(pull.queue.seconds)}` };
  }
  if (pull.conflict) return { dot: 'err', text: `Conflicts with ${branch}` };
  if (checks.failed) return { dot: 'err', text: `${checks.failed} of ${plural(all(checks), 'check')} failed` };
  if (pull.review === 'changes_requested') return { dot: 'warn', text: askedText(pull) };
  if (checks.running) return { dot: 'run', text: `${checks.passed} of ${plural(all(checks), 'check')} passed` };
  if (pull.waits_for_me) return { dot: 'warn', text: 'Waits for your review' };
  if (pull.draft) return { dot: 'none', text: 'Draft' };
  if (pull.auto) return { dot: 'run', text: 'Is merged when it is allowed' };
  if (pull.review === 'needed') return { dot: 'none', text: 'Waits for a review' };
  const good = [pull.review === 'approved' && 'Approved', checks.passed && `${plural(checks.passed, 'check')} passed`].filter(Boolean).join(', ');
  return { dot: pull.ready ? 'ok' : 'none', text: good || (pull.ready ? 'Can be merged' : 'Open') };
}

/** What holds a piece of work up. branch is the one it is on its way to. */
export function factOf(work: Pick<Coming, 'place' | 'step' | 'pull'>, branch: string): Fact {
  if (work.place === 1 && work.step) return { dot: 'run', text: STEP[work.step] };
  if (work.place) return { dot: 'none', text: `${nth(work.place)} in line` };
  return work.pull ? ofPull(work.pull, branch) : { dot: 'none', text: '' };
}

/** Whether a press can bring the pull request into its branch, and nothing else has to happen first. */
export function mergeable(pull: Full<ShippingPull>): pull is Full<ShippingPull> & { merge: MergeWay } {
  return !!pull.merge && !pull.checks.failed && pull.review !== 'changes_requested';
}

/** What a row has below it, when it has something. */
export function moreOf(pull: Full<ShippingPull> | null): string | undefined {
  const parts = [pull?.reviews && 'Reviews', pull && all(pull.checks) && 'Checks'].filter(Boolean);
  return parts.length === 2 ? 'Reviews and checks' : parts[0] || undefined;
}

/** How far that is what a tag started; nothing when it started nothing. */
export function runsFact(runs: WorkflowRun[]): Fact | undefined {
  if (!runs.length) return undefined;
  const having = (state: CheckState) => runs.filter((r) => r.state === state);
  const [failed, passed] = [having('failed'), having('passed')];
  if (failed.length) return { dot: 'err', text: `${failed.map((r) => r.name).join(', ')} failed` };
  if (having('running').length) return { dot: 'run', text: `${passed.length} of ${plural(runs.length, 'workflow')} finished` };
  return passed.length ? { dot: 'ok', text: `${runs.length === 1 ? runs[0].name : plural(passed.length, 'workflow')} passed` } : { dot: 'none', text: 'The workflows have no result' };
}

/** What became of a deployment. */
export function deployedFact(d: Pick<ShippingDeployment, 'state' | 'waits'>): Fact {
  if (d.waits) return { dot: 'warn', text: 'Waits for an approval' };
  if (d.state === 'failed') return { dot: 'err', text: 'Failed' };
  return d.state === 'passed' ? { dot: 'ok', text: 'Deployed' } : { dot: 'run', text: 'Started' };
}

/** What the state of a branch is called, for the dot beside its name. */
export function branchFact(repository: Repository): Fact | undefined {
  if (repository.failure) return { dot: 'err', text: `${repository.branch} fails` };
  if (!repository.checks) return undefined;
  if (repository.checks === 'running') return { dot: 'run', text: `The checks of ${repository.branch} run` };
  return repository.checks === 'passed' ? { dot: 'ok', text: `${repository.branch} passes` } : { dot: 'none', text: `The checks of ${repository.branch} have no result` };
}

/** "3 tasks and 2 commits since v0.7.0" */
export function waitingText(repository: Repository): string {
  const tasks = repository.waiting_tasks;
  const commits = repository.waiting.length - tasks;
  const what = [tasks && plural(tasks, 'task'), commits && plural(commits, tasks ? 'other commit' : 'commit')].filter(Boolean).join(' and ');
  // Of a long history only the newest commits are read.
  const more = repository.waiting_total > 0 && repository.waiting.length === 0 ? plural(repository.waiting_total, 'commit') : what;
  const last = repository.releases[0]?.tag;
  return last ? `${more} since ${last}` : more;
}
