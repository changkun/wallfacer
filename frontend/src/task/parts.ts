// The parts that the agent of a task has split it into. Each has an agent of its own, and its
// changes come into those of the whole task, which is the only one that a person merges.
import type { Task } from '../api/types';
import { t } from '../i18n';
import { listed } from '../lib/format';
import { LANDING_PROBLEM } from '../lib/labels';
import { isWorking } from '../lib/taskStatus';
import type { Dependency } from './dependencies';
import { stateOf } from './state';

/** Whether it is a part of another task. It is on no board, and its lead decides what becomes of it. */
export const isPart = ({ kind }: Pick<Task, 'kind'>): boolean => kind === 'part';

/** Whether parts of the task are not over, those that nobody has begun with among them. Its work is not finished then. */
export const hasOpenParts = ({ parts }: Pick<Task, 'parts'>): boolean => (parts?.done ?? 0) < (parts?.all ?? 0);

/** Whether its agent is called to go on with what has become of its parts, and has not read that yet. */
const isCalled = ({ inbox }: Pick<Task, 'inbox'>): boolean => !!inbox?.some((m) => m.about === 'parts' && !m.turn);

/**
 * The task as a person sees it. For the server a task stands still while others do its parts, and
 * until there is room for its agent to go on after them. For the person it is at work, and there is
 * nothing to look at or to merge yet. After turnsAlone turns without a person its agent goes on only
 * with one; 0 is never.
 */
export function asSeen<T extends Pick<Task, 'status' | 'parts' | 'failure_category' | 'inbox' | 'alone'>>(task: T, turnsAlone: number): T {
  const goesOn = task.status === 'waiting' && task.failure_category !== 'stopped'
    && (!!task.parts?.going || (isCalled(task) && (!turnsAlone || (task.alone ?? 0) < turnsAlone)));
  return goesOn ? { ...task, status: 'in_progress' } : task;
}

/** Whether only the parts of a task are at work, and not the agent that has split it. */
export const isLeftToParts = (task: Pick<Task, 'status' | 'parts' | 'steps' | 'inbox'>): boolean =>
  task.status === 'in_progress' && (!!task.parts?.going || isCalled(task)) && !task.steps?.some((s) => !s.outcome);

/** Whether an agent works on the task itself. */
export const isAgentAtWork = (task: Pick<Task, 'status' | 'parts' | 'steps' | 'inbox'>): boolean => isWorking(task) && !isLeftToParts(task);

/** "3 of 4 done": how far the parts are. */
export const partsDone = ({ parts }: Pick<Task, 'parts'>): string => t('{0} of {1} done', parts?.done ?? 0, parts?.all ?? 0);

/** Why a part stands where it does, while no agent works on it: the parts that it comes after, or how it ended. */
export function standsBecause(part: Task, dependencies: readonly Dependency[]): string {
  if (part.held_hooks) return LANDING_PROBLEM.hooks;
  const before = part.status === 'backlog' && part.failure_category !== 'stopped' ? dependencies.filter((d) => d.state !== 'done') : [];
  return before.length ? t('Waits for {0}', listed(before.map((d) => d.name))) : stateOf(part).label;
}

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
