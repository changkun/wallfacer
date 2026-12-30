// The parts that the agent of a task has split it into. Each has an agent of its own, and its
// changes come into those of the whole task, which is the only one that a person merges.
import type { Task } from '../api/types';
import { t } from '../i18n';
import { isWorking } from '../lib/taskStatus';

/** Whether it is a part of another task. It is on no board, and its lead decides what becomes of it. */
export const isPart = ({ kind }: Pick<Task, 'kind'>): boolean => kind === 'part';

/**
 * The task as a person sees it. For the server a task stands still while others do its parts. For
 * the person it is at work, and there is nothing to look at or to merge yet.
 */
export function asSeen<T extends Pick<Task, 'status' | 'parts' | 'failure_category'>>(task: T): T {
  const goesOn = task.status === 'waiting' && !!task.parts?.going && task.failure_category !== 'stopped';
  return goesOn ? { ...task, status: 'in_progress' } : task;
}

/** Whether only the parts of a task are at work, and not the agent that has split it. */
export const isLeftToParts = ({ status, parts, steps }: Pick<Task, 'status' | 'parts' | 'steps'>): boolean =>
  status === 'in_progress' && !!parts?.going && !steps?.some((s) => !s.outcome);

/** Whether an agent works on the task itself. */
export const isAgentAtWork = (task: Pick<Task, 'status' | 'parts' | 'steps'>): boolean => isWorking(task) && !isLeftToParts(task);

/** "3 of 4": how many of the parts are done. */
export const partsDone = ({ parts }: Pick<Task, 'parts'>): string => t('{0} of {1}', parts?.done ?? 0, parts?.all ?? 0);

/** What agents have used for the task, with those of its parts. */
export function usedInAll({ usage, parts, worked_ms = 0 }: Pick<Task, 'usage' | 'parts' | 'worked_ms'>): Pick<Task, 'usage'> & { worked_ms: number } {
  const of = parts?.usage;
  if (!of) return { usage, worked_ms };
  return {
    usage: {
      input_tokens: usage.input_tokens + of.input_tokens,
      output_tokens: usage.output_tokens + of.output_tokens,
      cache_read_input_tokens: usage.cache_read_input_tokens + of.cache_read_input_tokens,
      cache_creation_input_tokens: usage.cache_creation_input_tokens + of.cache_creation_input_tokens,
      cost_usd: usage.cost_usd + of.cost_usd,
    },
    worked_ms: worked_ms + (parts.worked_ms ?? 0),
  };
}
