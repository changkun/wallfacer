// What of the work the person sees first: the tasks that go no further without them, and those
// that an agent works on.
import { computed, onScopeDispose, ref } from 'vue';
import type { ChangeSize, Task } from '../api/types';
import type { AgentAction } from '../api/types.gen';
import { isReviewing } from '../hooks/review';
import { t, tn } from '../i18n';
import { waitsForHost } from '../landing/line';
import { instant, linesOf, time } from '../lib/format';
import { DOING, TASK_STATUS } from '../lib/labels';
import { isWorking } from '../lib/taskStatus';
import { actionInShort, actionInWords } from '../steps/words';
import { useTaskStore } from '../stores/tasks';
import { isLeftToParts } from './parts';
import { conflict, notesOf, questionOf, resolvesConflict, type Note } from './notes';

type Working = Pick<Task, 'status' | 'hooks' | 'steps' | 'started_at' | 'updated_at' | 'inbox' | 'targets' | 'parts' | 'plan'>;

/** The agent that does the work itself, which has no name of its own in what a task does. */
const WORKS = 'impl';

/** What is done for a task, in one line. */
export interface Doing {
  text: string;
  /** All of it, for the tooltip, where the text leaves out the folders of a file. */
  whole?: string;
  /** Since when the hook runs or the agent works. Its single actions take seconds. */
  since: string;
  /** The step that it belongs to, and since when it is done, for the tooltip. */
  title?: string;
}

/**
 * What is done for a task that is at work: the hook that runs, the conflict that is resolved, what its
 * agent does at this moment (see the store of the agents), or else its step.
 */
export function doingNow(task: Working, action: AgentAction | undefined): Doing {
  const { status, hooks, steps, started_at, updated_at } = task;
  const { label } = TASK_STATUS[status];
  if (status === 'committing') return { text: label, since: updated_at };
  if (isLeftToParts(task)) return { text: t('{0} of {1} parts', task.parts?.done ?? 0, task.parts?.all ?? 0), since: task.plan?.at(-1)?.at ?? updated_at };
  const hook = hooks?.findLast((r) => !r.outcome && !r.queued);
  const step = steps?.findLast((s) => !s.outcome);
  const since = [(hook ?? step)?.started, started_at].find((at) => !Number.isNaN(instant(at))) ?? updated_at;
  if (isReviewing({ hooks })) return { text: DOING.review!, since };
  if (hook?.name) return { text: hook.name, since };
  const named = step?.agent !== WORKS && step?.name;
  if (resolvesConflict(task)) return { text: named || conflict(task).text, since };
  if (action) return { text: actionInShort(action), whole: actionInWords(action), since, title: [named, t('Since {0}', time(action.since, true))].filter(Boolean).join('\n') };
  return { text: named || label, since };
}

/** Whether a task stands still while its parts go on. One that a person has stopped goes on only by what they do. */
export const partsGoOn = (task: Pick<Task, 'status' | 'parts' | 'failure_category'>): boolean => (
  task.status === 'waiting' && task.failure_category !== 'stopped' && !!task.parts?.going);

/** Whether a task goes no further before the person has done something. One that waits for its parts, for another task or for GitHub goes on by itself, and a routine is a schedule and no task. */
export function needsPerson(task: Task): boolean {
  if (task.kind === 'routine' || task.shared?.left || partsGoOn(task)) return false;
  return task.status === 'failed' || (task.status === 'waiting' && !task.asked?.length && !waitsForHost(task));
}
/** How many of the requirements of work that waits for the person are proven. */
export function provenOf({ status, evidence }: Pick<Task, 'status' | 'evidence'>): { shown: number; of: number } | null {
  const [shown, open] = [evidence?.shown ?? 0, evidence?.not_checked ?? 0];
  return status === 'waiting' && shown + open ? { shown, of: shown + open } : null;
}
/** Why it does, as its card says it: what is asked, or what speaks against the result. Without either there is one to look at, with what is known of it. */
export function reasonOf(task: Task, now: number, turnsAlone: number, size?: ChangeSize): Note {
  const asked = questionOf(task);
  if (asked) return { text: asked, tone: 'neutral' };
  const against = notesOf(task, { now, dependencies: [], turnsAlone }).find((n) => n.tone === 'err' || n.tone === 'warn');
  if (against) return against;
  const proven = provenOf(task);
  const known = [proven && tn(proven.of, '{1} of {0} requirement', '{1} of {0} requirements', proven.shown), size && linesOf(size)].filter(Boolean).join(' · ');
  return { text: known || t('Ready to review'), tone: 'neutral' };
}
const oldestFirst = (a: Task, b: Task) => a.updated_at.localeCompare(b.updated_at);

export function useWorkNow() {
  const tasks = useTaskStore();
  return {
    /** The one that waits longest first. */
    needs: computed(() => tasks.tasks.filter(needsPerson).sort(oldestFirst)),
    atWork: computed(() => tasks.tasks.filter((t) => t.kind !== 'routine' && isWorking(t)).sort(oldestFirst)),
  };
}

// A page can come before the one it replaces has gone, so they are counted.
const lists = ref(0);
/** Whether a page lists them now, and the sidebar need not name those at work a second time. */
export const workIsListed = computed(() => lists.value > 0);
/** Called by a page that lists them, for as long as it is there. */
export function listsWork(): void {
  lists.value++;
  onScopeDispose(() => { lists.value--; });
}
