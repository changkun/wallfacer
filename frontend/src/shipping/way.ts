// How far the work of a task has come, one line for each stage.
import type { CheckCounts, ShippingStage, ShippingStageName, ShippingStageState, ShippingWay } from '../api/types.gen';
import { nth, plural } from '../lib/format';
import { askedText, factOf, queueLeft, type Dot, type Fact } from './facts';

export type Way = ShippingWay;
type Stage = ShippingStage;

export interface StageLine extends Fact {
  key: string;
  name: string;
  /** Nothing has happened there yet. */
  ahead: boolean;
  /** Where the text leads. */
  href?: string;
  /** Stands in place of the text, and leads to its changes. */
  commit?: string;
  /** What can be opened below the line. */
  below?: 'reviews' | 'checks';
}

const DOT: Record<ShippingStageState, Dot> = { ahead: 'none', waits: 'none', runs: 'run', failed: 'err', done: 'ok' };

function checksText(checks: CheckCounts | undefined, state: ShippingStageState): string {
  if (!checks) return '';
  const all = checks.passed + checks.failed + checks.running + checks.no_result;
  return state === 'failed' ? `${checks.failed} of ${all} failed` : `${checks.passed} of ${all} passed`;
}

function reviewText({ pull }: Way): string {
  if (!pull) return '';
  if (pull.review === 'approved') return 'Approved';
  if (pull.review === 'changes_requested') return askedText(pull);
  if (pull.waits_for_me) return 'Waiting for you';
  return pull.reviews ? plural(pull.reviews, 'review') : 'Waiting for a review';
}

/** The host does not merge the pull request before it has what is new on the branch. */
export const needsUpdate = (way: Way): boolean => !!factOf(way, way.branch).behind;

type Told = Pick<StageLine, 'name' | 'text'> & Partial<StageLine>;
const TELL: Record<ShippingStageName, (way: Way, stage: Stage) => Told> = {
  pull: ({ pull }, { state }) => ({
    name: 'Pull request', text: pull ? `#${pull.number}` : { failed: 'Closed without merging', done: 'Merged', ahead: '', waits: '', runs: '' }[state], href: pull?.url,
  }),
  pull_checks: ({ pull }, { state }) => ({ name: 'Checks', text: checksText(pull?.checks, state), below: pull ? 'checks' : undefined }),
  review: (way, { state }) => ({
    name: 'Review', text: reviewText(way), below: way.pull?.reviews ? 'reviews' : undefined, dot: state === 'failed' ? 'warn' : DOT[state],
  }),
  queue: ({ pull }) => ({ name: 'Queue', text: !pull?.queue ? '' : pull.queue.fails ? 'Failed' : `${nth(pull.queue.position)}${queueLeft(pull.queue.seconds)}` }),
  branch: (way, { state }) => ({
    name: `On ${way.branch}`, commit: state === 'done' ? way.commit : undefined,
    text: state === 'done' ? '' : way.place ? factOf(way, way.branch).text : state === 'waits' ? 'Only on this computer' : needsUpdate(way) ? 'After an update' : '',
  }),
  checks: ({ branch }, { state }) => ({
    name: `Checks on ${branch}`, text: { failed: 'Failed', done: 'Passed', runs: 'Running', waits: 'No result yet', ahead: '' }[state],
    below: state === 'ahead' || state === 'waits' ? undefined : 'checks',
  }),
  released: (_, { state, of }) => ({ name: 'Released', text: of || (state === 'waits' ? 'Not yet' : '') }),
  deployed: (_, { state, of }) => ({ name: of ?? '', text: { failed: 'Failed', done: 'Deployed', runs: 'Started', waits: 'Not yet', ahead: '' }[state] }),
};

export const linesOf = (way: Way): StageLine[] => way.stages.map((stage) => ({
  key: `${stage.name} ${stage.of ?? ''}`, dot: DOT[stage.state], ahead: stage.state === 'ahead', ...TELL[stage.name](way, stage),
}));
