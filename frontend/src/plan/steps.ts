// The steps of next.ts as buttons: what each is called, and what it does.
import { useRouter } from 'vue-router';
import { taskLink } from '../lib/links';
import { useSpecStore, type Spec } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { nextFor, type Next, type Step } from './next';
import { nameOf } from './specStatus';
import { useSpecActions } from './useSpecActions';

export interface StepButton {
  label: string;
  /** What it does, where its word does not say it. */
  hint?: string;
  run: (spec: Spec) => unknown;
}

/** Tells what comes next for a spec, with the names of what it depends on. */
export function useNextOf() {
  const specs = useSpecStore();
  const tasks = useTaskStore();
  return (spec: Spec): Next | null => {
    const { dispatched_task_id: linked } = spec.spec;
    return nextFor(spec, {
      task: linked ? tasks.find(linked) : null,
      waitsFor: (spec.blocked_by ?? []).map((path) => {
        const other = specs.find(path, spec.workspace);
        return other ? nameOf(other) : path;
      }),
    });
  };
}

export function useSpecSteps() {
  const router = useRouter();
  const actions = useSpecActions();

  const steps: Record<Step, StepButton> = {
    validate: { label: 'Validate', hint: 'Mark it as ready to dispatch', run: actions.validate },
    dispatch: { label: 'Dispatch', hint: 'Put it on the board', run: actions.dispatch },
    reopen: { label: 'Reopen', hint: 'Make it a draft again', run: actions.reopen },
    dismiss: { label: 'Dismiss', hint: 'Mark as up to date', run: actions.keepAsIs },
    'open-task': { label: 'Open task', run: (spec) => router.push(taskLink(spec.spec.dispatched_task_id!)) },
    complete: { label: 'Complete', hint: 'Without a check', run: actions.markComplete },
    unlink: { label: 'Unlink', run: actions.clearLink },
    'add-header': { label: 'Add header', hint: 'Needed to validate and dispatch it', run: actions.addHeader },
  };
  return { actions, steps, nextOf: useNextOf() };
}
