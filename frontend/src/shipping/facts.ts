// The one fact that a row of the shipping page tells: what holds the work up, or
// how far it is. The first that is true counts, so the order is the message.
import type { CheckCounts, CheckState, HookRun, MergeWay, ShippingComing, ShippingDeployment, ShippingPage, ShippingProblem, ShippingPull, ShippingRepository, WorkflowRun } from '../api/types.gen';
import { t, tn } from '../i18n';
import { duration, listed, nth } from '../lib/format';
import { HOOK_OUTCOME, LANDING_STEP, type Glyph } from '../lib/labels';

export type Page = ShippingPage;
export type Repository = ShippingRepository;
export type Coming = ShippingComing;

/** The state in front of a row. "none" is a ring of dots: nothing has happened yet. */
export type Dot = 'ok' | 'merged' | 'err' | 'run' | 'warn' | 'none';
export const GLYPH_OF: Record<Dot, Glyph> = { ok: 'done', merged: 'merged', err: 'failed', run: 'run', warn: 'wait', none: 'todo' };
export interface Fact { dot: Dot; text: string; /** An update is what it needs next. */ behind?: true }

export const CHECK: Record<CheckState, Fact> = {
  passed: { dot: 'ok', text: t('Passed') },
  failed: { dot: 'err', text: t('Failed') },
  running: { dot: 'run', text: t('Running') },
  no_result: { dot: 'none', text: t('No result') },
};

export const PROBLEM: Record<ShippingProblem, string> = {
  not_connected: t('Connect GitHub to see checks and pull requests.'),
  connection_ended: t('The connection to GitHub has expired. Connect again to see checks and pull requests.'),
  no_access: t('The connection to GitHub has no access to this repository.'),
  limited: t('GitHub rate limit reached. Showing the last known state.'),
  no_answer: t('GitHub is unreachable. Showing the last known state.'),
  not_read: t('The repository could not be read.'),
};

const all = (c: CheckCounts) => c.passed + c.failed + c.running + c.no_result;

/** "Anna", "Anna and Bob", "Anna and 2 others" */
export function people(names: string[]): string {
  return names.length < 3 ? listed(names) : t('{0} and {1} others', names[0], names.length - 1);
}

/** "6m", or nothing when GitHub does not say how long it takes. */
export const queueLeft = (seconds: number) => (seconds ? duration(Math.max(1, Math.round(seconds / 60)) * 60_000) : '');
export const askedText = (pull: ShippingPull) => (pull.asked_by.length ? t('{0} requested changes', people(pull.asked_by)) : t('Changes requested'));

function queueText({ fails, position, seconds }: NonNullable<ShippingPull['queue']>): Fact {
  if (fails) return { dot: 'err', text: t('Failed in the merge queue') };
  const [place, left] = [nth(position), queueLeft(seconds)];
  return { dot: 'run', text: left ? t('{0} in the merge queue, about {1}', place, left) : t('{0} in the merge queue', place) };
}

function goodText({ review, checks: { passed }, ready }: ShippingPull): string {
  if (review === 'approved') return passed ? tn(passed, 'Approved, {0} check passed', 'Approved, {0} checks passed') : t('Approved');
  if (passed) return tn(passed, '{0} check passed', '{0} checks passed');
  return ready ? t('Ready to merge') : t('Open', { as: 'pull request' });
}

function ofPull(pull: ShippingPull, branch: string): Fact {
  const { checks } = pull;
  if (pull.queue) return queueText(pull.queue);
  if (pull.conflict) return { dot: 'err', text: t('Conflicts with {0}', branch) };
  if (checks.failed) return { dot: 'err', text: tn(all(checks), '{1} of {0} check failed', '{1} of {0} checks failed', checks.failed) };
  if (pull.review === 'changes_requested') return { dot: 'warn', text: askedText(pull) };
  if (checks.running) return { dot: 'run', text: tn(all(checks), '{1} of {0} check passed', '{1} of {0} checks passed', checks.passed) };
  if (pull.waits_for_me) return { dot: 'warn', text: t('Waiting for your review') };
  if (pull.draft) return { dot: 'none', text: t('Draft') };
  // An update can take approvals back, so a review that is missing comes first.
  if (pull.behind && pull.review !== 'needed') return { dot: 'warn', text: t('Behind {0}', branch), behind: true };
  if (pull.auto) return { dot: 'run', text: t('Auto-merge enabled') };
  if (pull.review === 'needed') return { dot: 'none', text: t('Waiting for a review') };
  return { dot: pull.ready ? 'ok' : 'none', text: goodText(pull) };
}

/** What holds a piece of work up. branch is the one it is on its way to. */
export function factOf(work: Pick<Coming, 'place' | 'step' | 'pull'>, branch: string): Fact {
  if (work.place === 1 && work.step) return { dot: 'run', text: LANDING_STEP[work.step] };
  if (work.place) return { dot: 'none', text: t('{0} in queue', nth(work.place)) };
  return work.pull ? ofPull(work.pull, branch) : { dot: 'none', text: '' };
}

/** Whether a press can bring the pull request into its branch, and nothing else has to happen first. */
export function mergeable(pull: ShippingPull): pull is ShippingPull & { merge: MergeWay } {
  return !!pull.merge && !pull.checks.failed && pull.review !== 'changes_requested';
}

/** What a row can have below it. */
export type Part = 'checks' | 'reviews' | 'both' | 'changes' | 'details' | 'output' | 'reason';

/** What the row of a pull request has below it, when it has something. */
export function partOf(pull: ShippingPull | null): Part | undefined {
  if (!pull) return undefined;
  const hasChecks = all(pull.checks) > 0;
  if (pull.reviews || pull.comments) return hasChecks ? 'both' : 'reviews';
  return hasChecks ? 'checks' : undefined;
}

/** How far that is what a tag started; nothing when it started nothing. */
export function runsFact(runs: WorkflowRun[]): Fact | undefined {
  if (!runs.length) return undefined;
  const having = (state: CheckState) => runs.filter((r) => r.state === state);
  const [failed, passed] = [having('failed'), having('passed')];
  if (failed.length) return { dot: 'err', text: t('{0} failed', failed.map((r) => r.name).join(t(', '))) };
  if (having('running').length) return { dot: 'run', text: tn(runs.length, '{1} of {0} workflow finished', '{1} of {0} workflows finished', passed.length) };
  if (!passed.length) return { dot: 'none', text: t('No workflow result') };
  return { dot: 'ok', text: runs.length === 1 ? t('{0} passed', runs[0].name) : tn(passed.length, '{0} workflow passed', '{0} workflows passed') };
}

/** What has become of the hooks after a release; nothing when there are none. */
export function hooksFact(runs: HookRun[]): Fact | undefined {
  if (!runs.length) return undefined;
  const wrong = runs.find((r) => r.outcome && r.outcome !== 'passed');
  if (wrong) return { dot: wrong.outcome === 'failed' ? 'err' : 'warn', text: t('{0}: {1}', wrong.name, HOOK_OUTCOME[wrong.outcome!]) };
  if (runs.some((r) => !r.outcome)) return { dot: 'run', text: t('Hooks are running') };
  return { dot: 'ok', text: runs.length === 1 ? t('{0} passed', runs[0].name) : tn(runs.length, '{0} hook passed', '{0} hooks passed') };
}

const WORST: Dot[] = ['err', 'warn', 'run', 'ok', 'merged', 'none'];
/** Of several facts the one that a person has to know first. */
export const worst = (...facts: (Fact | undefined)[]): Fact | undefined => facts.filter((f) => !!f).sort((a, b) => WORST.indexOf(a.dot) - WORST.indexOf(b.dot))[0];

/** What became of a deployment. */
export function deployedFact(d: Pick<ShippingDeployment, 'state' | 'waits'>): Fact {
  if (d.waits) return { dot: 'warn', text: t('Waiting for approval') };
  if (d.state === 'failed') return { dot: 'err', text: t('Failed') };
  return d.state === 'passed' ? { dot: 'ok', text: t('Deployed') } : { dot: 'run', text: t('Started', { as: 'state' }) };
}

/** What the state of a branch is called, for the dot beside its name. */
export function branchFact(repository: Repository): Fact | undefined {
  if (repository.failure) return { dot: 'err', text: t('{0} is failing', repository.branch) };
  if (!repository.checks) return undefined;
  if (repository.checks === 'running') return { dot: 'run', text: t('Checks on {0} are running', repository.branch) };
  return repository.checks === 'passed' ? { dot: 'ok', text: t('Checks on {0} passed', repository.branch) } : { dot: 'none', text: t('Checks on {0} have no result', repository.branch) };
}
