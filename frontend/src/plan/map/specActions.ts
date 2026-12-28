// What can be done with a spec from the graph. The server says which of these
// a spec allows; Plan has what each of them asks and sends.
import type { GraphNode } from '../../api/types';
import { useSpecActions } from '../useSpecActions';
import type { Spec } from '../../stores/specs';
import { useTaskStore } from '../../stores/tasks';

export type SpecAction = 'validate' | 'dispatch' | 'undispatch' | 'force-complete' | 'unstale' | 'unarchive';

export const SPEC_ACTIONS: Record<SpecAction, { label: string; title: string }> = {
  dispatch: { label: 'Dispatch', title: 'Make a task of it on the board' },
  validate: { label: 'Validate', title: 'Mark it as ready to be built' },
  undispatch: { label: 'Undispatch', title: 'Cancel its task' },
  'force-complete': { label: 'Mark as complete', title: 'Close it, whatever its tests say' },
  unstale: { label: 'Reopen as draft', title: 'Work on it again' },
  unarchive: { label: 'Unarchive', title: 'Bring it back among the specs' },
};

export const specActionsOf = (node: GraphNode) =>
  (Object.keys(SPEC_ACTIONS) as SpecAction[]).filter((a) => node.available_actions?.includes(a));

export function useSpecSteps() {
  const actions = useSpecActions();
  const tasks = useTaskStore();

  async function undispatch(spec: Spec) {
    const id = spec.spec.dispatched_task_id;
    // A task that cannot be read is taken for one that still runs.
    const task = id ? await tasks.load(id).catch(() => undefined) : null;
    await actions.undispatch(spec, task === undefined || (!!task && !['done', 'cancelled'].includes(task.status)));
  }
  const run: Record<SpecAction, (spec: Spec) => unknown> = {
    validate: actions.validate, dispatch: actions.dispatch, undispatch, 'force-complete': actions.markComplete, unstale: actions.reopen, unarchive: actions.unarchive,
  };
  return { busy: actions.busy, run: (spec: Spec, what: SpecAction) => run[what](spec) };
}
