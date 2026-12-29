// The commands and agents that the workspace has run on the work, each with how it has ended.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { HookMoment, HookOutcome, HookRun } from '../../api/types.gen';
import { HOOK_MOMENT, HOOK_OUTCOME } from '../../lib/labels';
import { folderNames } from '../../lib/paths';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { isOutdated } from '../notes';
import type { Check, CheckSource, Standing } from './checks';
import HookShown from './HookShown.vue';

const shown = markRaw(HookShown);
const MOMENTS = Object.keys(HOOK_MOMENT) as HookMoment[];

const STANDING: Record<HookOutcome, Standing> = { passed: 'passed', failed: 'failed', impossible: 'unclear', stopped: 'unclear' };

/** One that gets a copy ready checks nothing, so it is a line only when it has not worked. */
const isCheck = ({ moment, outcome }: HookRun) => moment !== 'made' || outcome === 'failed' || outcome === 'impossible';

export function useHookChecks(task: () => TaskRecord): CheckSource {
  const workspace = useOpenWorkspaceStore();
  const names = computed(() => (workspace.folders.length > 1 ? folderNames(workspace.folders) : null));

  function standing(run: HookRun): Pick<Check, 'standing' | 'word'> {
    if (!run.outcome) return { standing: 'running', word: 'Running' };
    if (isOutdated(task(), run)) return { standing: 'open', word: 'Before the last change' };
    return { standing: STANDING[run.outcome], word: HOOK_OUTCOME[run.outcome] };
  }
  return {
    checks: computed(() => (task().hooks ?? []).filter(isCheck).sort((a, b) => MOMENTS.indexOf(a.moment) - MOMENTS.indexOf(b.moment)).map((run, _, all): Check => {
      const folder = names.value?.get(run.folder);
      const twice = all.some((r) => r !== run && r.of === run.of && r.folder === run.folder);
      return {
        key: `hook ${run.moment} ${run.of} ${run.folder}`,
        where: folder ? { text: folder, title: run.folder } : undefined,
        name: run.name, note: twice ? HOOK_MOMENT[run.moment] : undefined, ...standing(run),
        opens: run.kind === 'command' || run.answers?.length
          ? { is: shown, props: { task: task().id, run, repeats: run.moment === 'done' && task().status === 'waiting' } } : undefined,
      };
    })),
  };
}
