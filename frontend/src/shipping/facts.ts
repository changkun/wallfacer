// The one fact that a row of the shipping page tells: what holds the work up, or
// how far it is. The first that is true counts, so the order is the message.
import type { CheckCounts, CheckState, HookRun, MergeWay, ShippingComing, ShippingDeployment, ShippingPage, ShippingProblem, ShippingPull, ShippingRepository, WorkflowRun } from '../api/types.gen';
import { duration, nth, plural } from '../lib/format';
import { HOOK_OUTCOME, LANDING_STEP, type Glyph } from '../lib/labels';

export type Page = ShippingPage;
export type Repository = ShippingRepository;
export type Coming = ShippingComing;

/** The state in front of a row. "none" is a ring of dots: nothing has happened yet. */
export type Dot = 'ok' | 'err' | 'run' | 'warn' | 'none';
export const GLYPH_OF: Record<Dot, Glyph> = { ok: 'done', err: 'failed', run: 'run', warn: 'wait', none: 'todo' };
export interface Fact { dot: Dot; text: string; /** An update is what it needs next. */ behind?: true }

export const CHECK: Record<CheckState, Fact> = {
  passed: { dot: 'ok', text: 'Passed' },
  failed: { dot: 'err', text: 'Failed' },
  running: { dot: 'run', text: 'Running' },
  no_result: { dot: 'none', text: 'No result' },
};

export const PROBLEM: Record<ShippingProblem, string> = {
  not_connected: 'Connect GitHub to see checks and pull requests.',
  connection_ended: 'The connection to GitHub has expired. Connect again to see checks and pull requests.',
  no_access: 'The connection to GitHub has no access to this repository.',
  limited: 'GitHub rate limit reached. Showing the last known state.',
  no_answer: 'GitHub is unreachable. Showing the last known state.',
  not_read: 'The repository could not be read.',
};

/** What the button does that gives a pull request back to the agent of its task. */
export const TELLS = 'Sends the failed checks and the review comments to the agent';

const all = (c: CheckCounts) => c.passed + c.failed + c.running + c.no_result;

/** "Anna", "Anna and Bob", "Anna and 2 others" */
export function people(names: string[]): string {
  if (names.length < 3) return names.join(' and ');
  return `${names[0]} and ${names.length - 1} others`;
}

/** ", about 6 min", or nothing when GitHub does not say how long it takes. */
export const queueLeft = (seconds: number) => (seconds ? `, about ${duration(Math.max(1, Math.round(seconds / 60)) * 60_000)}` : '');
export const askedText = (pull: ShippingPull) => (pull.asked_by.length ? `${people(pull.asked_by)} requested changes` : 'Changes requested');

function ofPull(pull: ShippingPull, branch: string): Fact {
  const { checks } = pull;
  if (pull.queue) {
    return pull.queue.fails ? { dot: 'err', text: 'Failed in the merge queue' }
      : { dot: 'run', text: `${nth(pull.queue.position)} in the merge queue${queueLeft(pull.queue.seconds)}` };
  }
  if (pull.conflict) return { dot: 'err', text: `Conflicts with ${branch}` };
  if (checks.failed) return { dot: 'err', text: `${checks.failed} of ${plural(all(checks), 'check')} failed` };
  if (pull.review === 'changes_requested') return { dot: 'warn', text: askedText(pull) };
  if (checks.running) return { dot: 'run', text: `${checks.passed} of ${plural(all(checks), 'check')} passed` };
  if (pull.waits_for_me) return { dot: 'warn', text: 'Waiting for your review' };
  if (pull.draft) return { dot: 'none', text: 'Draft' };
  // An update can take approvals back, so a review that is missing comes first.
  if (pull.behind && pull.review !== 'needed') return { dot: 'warn', text: `Behind ${branch}`, behind: true };
  if (pull.auto) return { dot: 'run', text: 'Auto-merge enabled' };
  if (pull.review === 'needed') return { dot: 'none', text: 'Waiting for a review' };
  const good = [pull.review === 'approved' && 'Approved', checks.passed && `${plural(checks.passed, 'check')} passed`].filter(Boolean).join(', ');
  return { dot: pull.ready ? 'ok' : 'none', text: good || (pull.ready ? 'Ready to merge' : 'Open') };
}

/** What holds a piece of work up. branch is the one it is on its way to. */
export function factOf(work: Pick<Coming, 'place' | 'step' | 'pull'>, branch: string): Fact {
  if (work.place === 1 && work.step) return { dot: 'run', text: LANDING_STEP[work.step] };
  if (work.place) return { dot: 'none', text: `${nth(work.place)} in queue` };
  return work.pull ? ofPull(work.pull, branch) : { dot: 'none', text: '' };
}

/** Whether a press can bring the pull request into its branch, and nothing else has to happen first. */
export function mergeable(pull: ShippingPull): pull is ShippingPull & { merge: MergeWay } {
  return !!pull.merge && !pull.checks.failed && pull.review !== 'changes_requested';
}

/** What a row has below it, when it has something. */
export function moreOf(pull: ShippingPull | null): string | undefined {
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
  return passed.length ? { dot: 'ok', text: `${runs.length === 1 ? runs[0].name : plural(passed.length, 'workflow')} passed` } : { dot: 'none', text: 'No workflow result' };
}

/** What has become of the hooks after a release; nothing when there are none. */
export function hooksFact(runs: HookRun[]): Fact | undefined {
  if (!runs.length) return undefined;
  const wrong = runs.find((r) => r.outcome && r.outcome !== 'passed');
  if (wrong) return { dot: wrong.outcome === 'failed' ? 'err' : 'warn', text: `${wrong.name}: ${HOOK_OUTCOME[wrong.outcome!]}` };
  if (runs.some((r) => !r.outcome)) return { dot: 'run', text: 'Hooks are running' };
  return { dot: 'ok', text: `${runs.length === 1 ? runs[0].name : plural(runs.length, 'hook')} passed` };
}

const WORST: Dot[] = ['err', 'warn', 'run', 'ok', 'none'];
/** Of several facts the one that a person has to know first. */
export const worst = (...facts: (Fact | undefined)[]): Fact | undefined => facts.filter((f) => !!f).sort((a, b) => WORST.indexOf(a.dot) - WORST.indexOf(b.dot))[0];

/** What became of a deployment. */
export function deployedFact(d: Pick<ShippingDeployment, 'state' | 'waits'>): Fact {
  if (d.waits) return { dot: 'warn', text: 'Waiting for approval' };
  if (d.state === 'failed') return { dot: 'err', text: 'Failed' };
  return d.state === 'passed' ? { dot: 'ok', text: 'Deployed' } : { dot: 'run', text: 'Started' };
}

/** What the state of a branch is called, for the dot beside its name. */
export function branchFact(repository: Repository): Fact | undefined {
  if (repository.failure) return { dot: 'err', text: `${repository.branch} is failing` };
  if (!repository.checks) return undefined;
  if (repository.checks === 'running') return { dot: 'run', text: `Checks on ${repository.branch} are running` };
  return repository.checks === 'passed' ? { dot: 'ok', text: `Checks on ${repository.branch} passed` } : { dot: 'none', text: `Checks on ${repository.branch} have no result` };
}
