// How far the work of a task has come, one line for each stage.
import type { CheckCounts, ShippingStage, ShippingStageName, ShippingStageState, ShippingWay } from '../api/types.gen';
import { t, tn } from '../i18n';
import type { TaskPullRef } from '../landing/pulls';
import { nth } from '../lib/format';
import { MERGED } from '../lib/labels';
import { askedText, factOf, queueLeft, type Dot, type Fact } from './facts';

export type Way = ShippingWay;
type Stage = ShippingStage;

export interface StageLine extends Fact {
  key: string;
  name: string;
  /** Nothing has happened there yet. */
  ahead: boolean;
  /** The pull request, whose number follows the text. */
  pull?: TaskPullRef;
  /** Stands in place of the text, and leads to its changes. */
  commit?: string;
  /** What can be opened below the line. */
  below?: 'reviews' | 'checks';
}

const DOT: Record<ShippingStageState, Dot> = { ahead: 'none', waits: 'none', runs: 'run', failed: 'err', done: 'ok' };

function checksText(checks: CheckCounts | undefined, state: ShippingStageState): string {
  if (!checks) return '';
  const all = checks.passed + checks.failed + checks.running + checks.no_result;
  return state === 'failed' ? t('{0} of {1} failed', checks.failed, all) : t('{0} of {1} passed', checks.passed, all);
}

function reviewText({ pull }: Way): string {
  if (!pull) return '';
  if (pull.review === 'approved') return t('Approved');
  if (pull.review === 'changes_requested') return askedText(pull);
  if (pull.waits_for_me) return t('Waiting for you', { as: 'reviewer' });
  if (!pull.reviews && (pull.review === 'needed' || !pull.comments)) return t('Waiting for a review');
  return [pull.reviews && tn(pull.reviews, '{0} review', '{0} reviews'), pull.comments && tn(pull.comments, '{0} comment', '{0} comments')].filter(Boolean).join(t(', '));
}

function queueText({ pull }: Way): string {
  if (!pull?.queue) return '';
  if (pull.queue.fails) return t('Failed');
  const [place, left] = [nth(pull.queue.position), queueLeft(pull.queue.seconds)];
  return left ? t('{0}, about {1}', place, left) : place;
}

/** The host does not merge the pull request before it has what is new on the branch. */
export const needsUpdate = (way: Way): boolean => !!factOf(way, way.branch).behind;

const isMerged = (way: Way) => way.stages.some((s) => s.name === 'branch' && s.state === 'done');

/** What has become of a pull request that is not open. */
const ENDED: Record<ShippingStageState, string> = { failed: t('Closed without merging'), done: MERGED.label, ahead: '', waits: '', runs: '' };

/**
 * The pull request of the work, which the server names only while it is open: of those of its task the last one in the
 * folder that has brought it to where it is.
 */
function pullIn(way: Way, pulls: readonly TaskPullRef[]): TaskPullRef | undefined {
  if (way.pull) return { id: '', folder: way.folder, number: way.pull.number, url: way.pull.url, state: 'open' };
  return pulls.findLast((p) => p.folder === way.folder && (!p.landed || p.landed === way.commit));
}

type Told = Pick<StageLine, 'name' | 'text'> & Partial<StageLine>;
const TELL: Record<ShippingStageName, (way: Way, stage: Stage, pulls: readonly TaskPullRef[]) => Told> = {
  pull: (way, { state }, pulls) => {
    const pull = pullIn(way, pulls);
    return { name: t('Pull request'), dot: isMerged(way) ? 'merged' : DOT[state], text: pull?.state === 'open' ? '' : ENDED[state], pull };
  },
  pull_checks: ({ pull }, { state }) => ({ name: t('Checks'), text: checksText(pull?.checks, state), below: pull ? 'checks' : undefined }),
  review: (way, { state }) => ({
    name: t('Review'), text: reviewText(way), below: way.pull?.reviews || way.pull?.comments ? 'reviews' : undefined, dot: state === 'failed' ? 'warn' : DOT[state],
  }),
  queue: (way) => ({ name: t('Queue', { as: 'of merges' }), text: queueText(way) }),
  branch: (way, { state }) => ({
    name: t('On {0}', way.branch), commit: state === 'done' ? way.commit : undefined,
    text: state === 'done' ? '' : way.place ? factOf(way, way.branch).text : state === 'waits' ? t('Only on this computer') : needsUpdate(way) ? t('After an update') : '',
  }),
  checks: ({ branch }, { state }) => ({
    name: t('Checks on {0}', branch), text: { failed: t('Failed'), done: t('Passed'), runs: t('Running'), waits: t('No result yet'), ahead: '' }[state],
    below: state === 'ahead' || state === 'waits' ? undefined : 'checks',
  }),
  released: (_, { state, of }) => ({ name: t('Released'), text: of || (state === 'waits' ? t('Not yet') : '') }),
  deployed: (_, { state, of }) => ({ name: of ?? '', text: { failed: t('Failed'), done: t('Deployed'), runs: t('Started', { as: 'state' }), waits: t('Not yet'), ahead: '' }[state] }),
};

export const linesOf = (way: Way, pulls: readonly TaskPullRef[] = []): StageLine[] => way.stages.map((stage) => ({
  key: `${stage.name} ${stage.of ?? ''}`, dot: DOT[stage.state], ahead: stage.state === 'ahead', ...TELL[stage.name](way, stage, pulls),
}));
