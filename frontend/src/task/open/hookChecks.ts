// The commands and agents that the workspace has run on the work, each with how it has ended.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { HookMoment, HookOutcome, HookRun } from '../../api/types.gen';
import { HOOK_MOMENT, HOOK_OUTCOME } from '../../lib/labels';
import { folderNames } from '../../lib/paths';
import { call } from '../../stores/call';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { isOutdated } from '../notes';
import type { Check, CheckSource, Standing } from './checks';
import HookShown from './HookShown.vue';

const shown = markRaw(HookShown);
const MOMENTS = Object.keys(HOOK_MOMENT) as HookMoment[];

const STANDING: Record<HookOutcome, Standing> = { passed: 'passed', failed: 'failed', impossible: 'unclear', stopped: 'unclear' };

/** How a run stands, also one that comes after the merge. */
export function standingOf(run: HookRun): Pick<Check, 'standing' | 'word'> {
  if (run.outcome) return { standing: STANDING[run.outcome], word: HOOK_OUTCOME[run.outcome] };
  return run.queued ? { standing: 'open', word: 'Queued' } : { standing: 'running', word: 'Running' };
}

/** What a press on the line of a run shows, once there is something. */
export const outputOf = (at: string, run: HookRun, again?: () => Promise<unknown>): Check['opens'] => (
  run.kind === 'command' || run.answers?.length ? { is: shown, props: { at, run, again } } : undefined);

/** One that gets a copy ready checks nothing, so it is a line only when it has not worked. */
const isCheck = ({ moment, outcome }: HookRun) => moment !== 'made' || outcome === 'failed' || outcome === 'impossible';

export function useHookChecks(task: () => TaskRecord): CheckSource {
  const workspace = useOpenWorkspaceStore();
  const names = computed(() => (workspace.folders.length > 1 ? folderNames(workspace.folders) : null));

  /** Before the merge the task has to wait, and after it the hook has to have ended. */
  const repeats = (run: HookRun) => (run.moment === 'done' ? task().status === 'waiting' : run.moment === 'landed' && task().status === 'done' && !!run.outcome);
  return {
    checks: computed(() => (task().hooks ?? []).filter(isCheck).sort((a, b) => MOMENTS.indexOf(a.moment) - MOMENTS.indexOf(b.moment)).map((run, _, all): Check => {
      const folder = names.value?.get(run.folder);
      const twice = all.some((r) => r !== run && r.of === run.of && r.folder === run.folder);
      return {
        key: `hook ${run.moment} ${run.of} ${run.folder}`,
        where: folder ? { text: folder, title: run.folder } : undefined,
        name: run.name, note: twice ? HOOK_MOMENT[run.moment] : undefined,
        ...(run.outcome && isOutdated(task(), run) ? { standing: 'open', word: 'Before the last change' } : standingOf(run)),
        opens: outputOf(`/tasks/${task().id}/hooks`, run, repeats(run) ? () => call('POST /tasks/{id}/hooks/{run}/again', { id: task().id, run: run.id }) : undefined),
      };
    })),
  };
}
