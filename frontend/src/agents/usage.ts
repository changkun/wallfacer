// What each workflow and each agent has worked on among the tasks of the board, what they are at
// now, and how the last run ended.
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

/** How a run is, and when that was so at last. */
export interface Run { glyph: Glyph; at?: string }

const newest = (tasks: Task[]): Task | undefined => tasks.toSorted((a, b) => instant(b.created_at) - instant(a.created_at))[0];
/** The last run of a workflow, with the state of its task. */
export function lastRunOf(tasks: readonly Task[], workflow: string): Run | undefined {
  const task = newest(runsOf(tasks, workflow));
  return task && { glyph: TASK_STATUS[task.status].glyph, at: task.updated_at };
}
/** The last run of an agent, with what it did last in the task. */
export function lastRunOfAgent(tasks: readonly Task[], agent: string): Run | undefined {
  const task = newest(runsOfAgent(tasks, agent));
  const step = task?.steps!.findLast((s) => s.agent === agent);
  return step && { glyph: step.outcome ? STEP_OUTCOME[step.outcome].glyph : isWorking(task!) ? 'run' : 'cancelled', at: step.ended ?? step.started };
}
/** Whether an agent has a task now. One that works has a turn without an end. */
export const isAt = (task: Task, agent: string): boolean => isWorking(task) && !!task.steps?.some((s) => s.agent === agent && !s.outcome);
