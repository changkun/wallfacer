// The commands, the agents and the reviews that have judged the work, each with how it has ended.
import { computed, markRaw } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { HookMoment, HookOutcome, HookRun } from '../../api/types.gen';
import { plural } from '../../lib/format';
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

/** What has come of a run: how many problems it has found, or how many of several reviewers have passed the work. */
function wordOf({ outcome, problems, answers = [] }: HookRun & { outcome: HookOutcome }): string {
  if (outcome === 'failed' && problems) return plural(problems, 'problem');
  const votes = answers.filter((a) => a.outcome);
  const passed = votes.filter((a) => a.outcome === 'passed').length;
  return outcome === 'passed' && passed < votes.length ? `${passed} of ${votes.length} passed` : HOOK_OUTCOME[outcome];
}

/** How a run stands on the work as it is now. */
function standingOf(task: TaskRecord, run: HookRun): Pick<Check, 'standing' | 'word'> {
  const { outcome } = run;
  if (!outcome) return { standing: 'running', word: 'Running' };
  if (isOutdated(task, run)) return { standing: 'open', word: 'Before the last change' };
  return { standing: STANDING[outcome], word: wordOf({ ...run, outcome }) };
}

/** What the line opens: what was printed or said, which an agent has only once it has ended. */
const isTold = ({ kind, outcome, answers }: HookRun) => kind === 'command' || (kind === 'review' ? !!outcome && outcome !== 'stopped' : !!answers?.length);

/** What a test of an earlier version is called, of which only the outcome was kept. */
const FORMER_TEST = 'test';
/** Whether the hook can run again now. */
const repeats = (task: TaskRecord, { moment, kind, of }: HookRun) => task.status === 'waiting' && (kind === 'review' || (moment === 'done' && of !== FORMER_TEST));

export function useHookChecks(task: () => TaskRecord): CheckSource {
  const workspace = useOpenWorkspaceStore();
  const names = computed(() => (workspace.folders.length > 1 ? folderNames(workspace.folders) : null));

  return {
    checks: computed(() => (task().hooks ?? []).filter(isCheck).sort((a, b) => MOMENTS.indexOf(a.moment) - MOMENTS.indexOf(b.moment)).map((run, _, all): Check => {
      const folder = names.value?.get(run.folder);
      const twice = all.some((r) => r !== run && r.of === run.of && r.folder === run.folder);
      return {
        key: `hook ${run.moment} ${run.of} ${run.folder}`,
        where: folder ? { text: folder, title: run.folder } : undefined,
        name: run.name, note: run.since ? `${plural(run.since, 'commit')} since` : twice ? HOOK_MOMENT[run.moment] : undefined, ...standingOf(task(), run),
        opens: isTold(run) ? { is: shown, props: { task: task().id, run, repeats: repeats(task(), run) } } : undefined,
      };
    })),
  };
}
