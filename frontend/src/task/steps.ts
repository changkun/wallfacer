// What a person can do at once with a task that waits for them, wherever it is listed.
import { computed } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import type { Task } from '../api/types';
import { t } from '../i18n';
import { taskLink } from '../lib/links';
import { hasWork, useTaskActions } from './actions';
import { taskName } from './dependencies';
import { questionOf } from './notes';

export interface Step {
  label: string;
  /** What the word leaves open. */
  title?: string;
  /** With the name of the task, for a screen reader. */
  spoken: string;
  /** Where it leads. One that acts at once has run in its place, which answers whether it was done. */
  to?: RouteLocationRaw;
  run?: () => Promise<boolean>;
  busy?: boolean;
  merges?: boolean;
}

/**
 * The usual step is the first: an answer to a question of the agent, what moves the task forward,
 * or a look at its changes. Beside the answer, a task without a changed file can be closed.
 */
export function useSteps(of: () => Task | undefined) {
  const actions = useTaskActions();
  return computed<Step[]>(() => {
    const task = of();
    if (!task) return [];
    const name = `“${taskName(task)}”`;
    const steps: Step[] = [];
    const asks = !!questionOf(task);
    if (asks) steps.push({ label: t('Answer'), spoken: t('Answer {0}', name), to: taskLink(task.id) });
    const main = actions.onCard(task);
    if (main) {
      const { label, title, merges } = actions.named(task, main);
      steps.push({ label, title, merges, spoken: t('{0} {1}', { as: 'action and task' }, label, name), run: () => actions.run(task, main), busy: actions.busy(task) });
    }
    if (!asks && !task.unchanged && hasWork(task)) steps.push({ label: t('Changes'), spoken: t('Changes of {0}', name), to: taskLink(task.id, 'changes') });
    return steps;
  });
}
