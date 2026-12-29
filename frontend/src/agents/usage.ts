// How often each workflow and each agent has worked on the tasks of the board, and how that ended.
import type { Task } from '../api/types';
import { instant } from '../lib/format';
import { STEP_OUTCOME, TASK_STATUS, type Glyph } from '../lib/labels';
import { isWorking } from '../task/open/live';
import { USUAL } from './definitions';

export interface Usage {
  /** By short name, the oldest run first. */
  workflows: Map<string, Glyph[]>;
  agents: Map<string, Glyph[]>;
}

/** What a workflow has worked on: a task whose agents have begun. */
export const hasRun = (t: Task) => t.kind !== 'routine' && !!t.steps?.length;
const workflowOfTask = (t: Task) => t.flow_id || USUAL;
export const runsOf = (tasks: readonly Task[], workflow: string) => tasks.filter((t) => hasRun(t) && workflowOfTask(t) === workflow);

export function usageOf(tasks: readonly Task[]): Usage {
  const usage: Usage = { workflows: new Map(), agents: new Map() };
  const add = (to: Map<string, Glyph[]>, slug: string, glyph: Glyph) => {
    if (!to.has(slug)) to.set(slug, []);
    to.get(slug)!.push(glyph);
  };
  for (const task of tasks.filter(hasRun).sort((a, b) => instant(a.created_at) - instant(b.created_at))) {
    add(usage.workflows, workflowOfTask(task), TASK_STATUS[task.status].glyph);
    const last = new Map(task.steps!.map((s) => [s.agent, s]));
    for (const [agent, step] of last) add(usage.agents, agent, step.outcome ? STEP_OUTCOME[step.outcome].glyph : isWorking(task) ? 'run' : 'cancelled');
  }
  return usage;
}
