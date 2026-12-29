// The commands, the agents and the reviews that have judged the work, each with how it has ended.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { HookMoment, HookOutcome, HookRun } from '../../api/types.gen';
import { plural } from '../../lib/format';
import { HOOK_MOMENT, HOOK_OUTCOME, HOOK_WHEN } from '../../lib/labels';
import { folderNames } from '../../lib/paths';
import { call } from '../../stores/call';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { isOutdated } from '../notes';
import { OUTDATED, type Check, type CheckSource, type Standing } from './checks';
import HookShown from './HookShown.vue';
import ReviewFound from './ReviewFound.vue';

const [shown, found] = [markRaw(HookShown), markRaw(ReviewFound)];
const MOMENTS = Object.keys(HOOK_MOMENT) as HookMoment[];

const STANDING: Record<HookOutcome, Standing> = { passed: 'passed', failed: 'failed', impossible: 'unclear', stopped: 'unclear' };

/** What has come of a run: how many problems it has found, or how many of several reviewers have passed the work. */
function wordOf({ problems, answers = [] }: HookRun, outcome: HookOutcome): string {
  if (outcome === 'failed' && problems) return plural(problems, 'problem');
  const votes = answers.filter((a) => a.outcome);
  const passed = votes.filter((a) => a.outcome === 'passed').length;
  return outcome === 'passed' && passed < votes.length ? `${passed} of ${votes.length} passed` : HOOK_OUTCOME[outcome];
}

/** How a run stands, also one that comes after the merge. */
export function standingOf(run: HookRun): Pick<Check, 'standing' | 'word'> {
  if (run.outcome) return { standing: STANDING[run.outcome], word: wordOf(run, run.outcome) };
  return run.queued ? { standing: 'open', word: 'Queued' } : { standing: 'running', word: 'Running' };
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
    if (moment === 'landed') return task().status === 'done' && !!outcome;
    return task().status === 'waiting' && (kind === 'review' || (moment === 'done' && of !== FORMER_TEST));
  }
  return {
    checks: computed(() => (task().hooks ?? []).filter(isCheck).sort((a, b) => MOMENTS.indexOf(a.moment) - MOMENTS.indexOf(b.moment)).map((run, _, all): Check => {
      const folder = names.value?.get(run.folder);
      const twice = all.some((r) => r !== run && r.of === run.of && r.folder === run.folder);
      const again = repeats(run) ? () => call('POST /tasks/{id}/hooks/{run}/again', { id: task().id, run: run.id }) : undefined;
      return {
        key: `hook ${run.moment} ${run.of} ${run.folder}`,
        where: folder ? { text: folder, title: run.folder } : undefined,
        name: run.name, note: run.since ? `${plural(run.since, 'commit')} since` : twice ? HOOK_WHEN[run.moment] : undefined,
        ...(run.outcome && isOutdated(task(), run) ? { standing: 'open', word: OUTDATED } : standingOf(run)),
        opens: run.kind === 'review' ? foundBy(task().id, run, again) : outputOf(`/tasks/${task().id}/hooks`, run, again),
      };
    })),
  };
}
