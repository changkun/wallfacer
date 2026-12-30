// The commands, the agents and the reviews that have judged the work, each with how it has ended.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { HookMoment, HookOutcome, HookRun, WorkVerdict } from '../../api/types.gen';
import { hookName } from '../../hooks/review';
import { t, tn } from '../../i18n';
import { HOOK_MOMENT, HOOK_OUTCOME } from '../../lib/labels';
import { folderNames } from '../../lib/paths';
import { call } from '../../stores/call';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useResource } from '../../ui/resource';
import { isOutdated } from '../notes';
import { isPart } from '../parts';
import { OUTDATED, type Check, type CheckSource, type Standing } from './checks';
import HookShown from './HookShown.vue';
import ProblemShown from './ProblemShown.vue';
import { problemsOf } from './problems';
import ReviewFound from './ReviewFound.vue';
import { stoppedBy } from './toSettle';
import { loadVerdict, useReviewerMark } from './verdicts';

const [shown, found, problem] = [markRaw(HookShown), markRaw(ReviewFound), markRaw(ProblemShown)];
const MOMENTS = Object.keys(HOOK_MOMENT) as HookMoment[];

// Before the merge it is the person who has stopped one, and who knows that.
const STANDING: Record<HookOutcome, Standing> = { passed: 'passed', failed: 'failed', impossible: 'unclear', stopped: 'open' };

/** What has come of a run: how many problems it has found, or how many of several reviewers have passed the work. */
function wordOf({ problems, answers = [] }: HookRun, outcome: HookOutcome): string {
  if (outcome === 'failed' && problems) return tn(problems, '{0} problem', '{0} problems');
  const votes = answers.filter((a) => a.outcome);
  const passed = votes.filter((a) => a.outcome === 'passed').length;
  return outcome === 'passed' && passed < votes.length ? t('{0} of {1} passed', passed, votes.length) : HOOK_OUTCOME[outcome];
}

/** How a run stands, also one that comes after the merge. */
export function standingOf(run: HookRun): Pick<Check, 'standing' | 'word'> {
  if (run.outcome) return { standing: STANDING[run.outcome], word: wordOf(run, run.outcome) };
  return run.queued ? { standing: 'open', word: t('Queued') } : { standing: 'running', word: t('Running') };
}

/** What a press on the line of a run shows, once there is something. */
export const outputOf = (at: string, run: HookRun, again?: () => Promise<unknown>): Check['opens'] => (
  run.kind === 'command' || run.answers?.length ? { is: shown, props: { at, run, again } } : undefined);

/** What a press on the line of a review shows. One that was stopped has found nothing. */
const foundBy = (task: string, run: HookRun, again?: () => Promise<unknown>): Check['opens'] => (
  run.outcome && run.outcome !== 'stopped' ? { is: found, props: { task, run, again } } : undefined);

/** One that gets a copy ready checks nothing, so it is a line only when it has not worked. */
const isCheck = ({ moment, outcome }: HookRun) => moment !== 'made' || outcome === 'failed' || outcome === 'impossible';

/** What a test of an earlier version is called, of which only the outcome was kept. */
const FORMER_TEST = 'test';

export function useHookChecks(task: () => TaskRecord): CheckSource {
  const workspace = useOpenWorkspaceStore();
  const names = computed(() => (workspace.folders.length > 1 ? folderNames(workspace.folders) : null));

  /** Before the merge the task has to wait, and after it the hook has to have ended. */
  function repeats({ moment, kind, of, outcome }: HookRun): boolean {
    if (isPart(task())) return false; // Its agent goes on after a message; the server repeats nothing for a part alone.
    if (moment === 'landed') return task().status === 'done' && !!outcome;
    return task().status === 'waiting' && (kind === 'review' || (moment === 'done' && of !== FORMER_TEST));
  }

  const isCurrent = (run: HookRun) => !!run.outcome && !isOutdated(task(), run);
  const refusing = computed(() => (task().hooks ?? []).filter((r) => r.kind === 'review' && r.outcome === 'failed' && isCurrent(r)));
  // One that cannot be loaded stays the line of its review, which says so when it is opened.
  const verdicts = useResource(
    async (signal) => new Map(await Promise.all(refusing.value.map(async ({ id }) => [id, await loadVerdict(task().id, id, signal).catch(() => null)] as const))),
    { reloadOn: [() => refusing.value.map((r) => r.id).join()] },
  );
  const markOf = useReviewerMark();

  /** What a review has found, one line for each problem. */
  function problemsIn(run: HookRun, { votes }: WorkVerdict, again?: Check['again']): Check[] {
    return problemsOf({ outcome: 'failed', votes }).map(({ models, withdrawn, ...p }) => ({
      ...p, key: `${run.id} ${p.key}`, standing: withdrawn ? 'open' : 'failed', by: votes.length > 1 ? models.map(markOf) : undefined,
      opens: { is: problem, props: { note: p.note, place: p.where?.title, votes, again } },
    }));
  }

  /** What is wrong, as the agent is told it. It has the output of a hook, and can repeat a command. */
  const fixOf = ({ kind, name, folder }: HookRun) => (kind === 'command'
    ? `\`${name}\` fails${names.value?.has(folder) ? ` in ${names.value.get(folder)}` : ''}.` : `The work does not pass “${name}”.`);

  function checksOf(run: HookRun, all: readonly HookRun[]): Check[] {
    const again = repeats(run) ? () => call('POST /tasks/{id}/hooks/{run}/again', { id: task().id, run: run.id }) : undefined;
    const isRefusing = refusing.value.includes(run);
    if (isRefusing && !verdicts.data.value) return []; // its problems have their room
    const verdict = isRefusing && verdicts.data.value!.get(run.id);
    const problems = verdict ? problemsIn(run, verdict, again) : [];
    if (problems.some((p) => p.standing === 'failed')) return problems;
    const folder = names.value?.get(run.folder);
    const twice = all.some((r) => r !== run && r.of === run.of && r.folder === run.folder);
    // The agent can do nothing about one that could not run.
    const inLine = run.outcome === 'impossible' && isCurrent(run) ? again : undefined;
    return [{
      key: `hook ${run.moment} ${run.of} ${run.folder}`,
      where: folder ? { text: folder, title: run.folder } : undefined,
      name: hookName(run), note: run.since ? tn(run.since, '{0} commit since', '{0} commits since') : twice ? HOOK_MOMENT[run.moment] : undefined,
      ...(run.outcome && !isCurrent(run) ? { standing: 'open', word: OUTDATED } : standingOf(run)),
      fix: run.outcome === 'failed' && run.moment !== 'landed' ? fixOf(run) : undefined, again: inLine,
      opens: run.kind === 'review' ? foundBy(task().id, run, inLine ? undefined : again) : outputOf(`/tasks/${task().id}/hooks`, run, inLine ? undefined : again),
    }];
  }

  return {
    checks: computed(() => (task().hooks ?? []).filter((r) => isCheck(r) && r !== stoppedBy(task())).sort((a, b) => MOMENTS.indexOf(a.moment) - MOMENTS.indexOf(b.moment)).flatMap((run, _, all) => checksOf(run, all))),
    of: verdicts,
    room: () => ({ open: refusing.value.reduce((n, r) => n + (r.problems ?? 1), 0), rest: 0 }),
  };
}
