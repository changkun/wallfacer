// What each workflow and each agent has worked on among the tasks of the board, what they are at
// now, and how it ended.
import type { Task } from '../api/types';
import { instant } from '../lib/format';
import { STEP_OUTCOME, TASK_STATUS, type Glyph } from '../lib/labels';
import { isWorking } from '../lib/taskStatus';
import { USUAL } from './definitions';

/** A task whose agents have begun. */
const hasRun = (t: Task) => t.kind !== 'routine' && !!t.steps?.length;

/** The tasks that ran a workflow. */
export const runsOf = (tasks: readonly Task[], workflow: string) => tasks.filter((t) => hasRun(t) && (t.flow_id || USUAL) === workflow);
/** The tasks that an agent has worked on, alone or as a step of any workflow. */
export const runsOfAgent = (tasks: readonly Task[], agent: string) => tasks.filter((t) => hasRun(t) && t.steps!.some((s) => s.agent === agent));

const oldestFirst = (tasks: Task[]) => tasks.toSorted((a, b) => instant(a.created_at) - instant(b.created_at));
/** How the runs of a workflow ended, the oldest first: the state of each task. */
export const endsOf = (tasks: readonly Task[], workflow: string): Glyph[] => oldestFirst(runsOf(tasks, workflow)).map((t) => TASK_STATUS[t.status].glyph);
/** How the runs of an agent ended, the oldest first: the last thing that it did in each task. */
export function endsOfAgent(tasks: readonly Task[], agent: string): Glyph[] {
  return oldestFirst(runsOfAgent(tasks, agent)).map((t) => {
    const { outcome } = t.steps!.findLast((s) => s.agent === agent)!;
    return outcome ? STEP_OUTCOME[outcome].glyph : isWorking(t) ? 'run' : 'cancelled';
  });
}
/** Whether an agent has a task now. One that works has a turn without an end. */
export const isAt = (task: Task, agent: string): boolean => isWorking(task) && !!task.steps?.some((s) => s.agent === agent && !s.outcome);
