// The steps of next.ts as buttons: what each is called, and what it does.
import { useRouter } from 'vue-router';
import { t } from '../i18n';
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
    validate: { label: t('Validate'), hint: t('Mark it as ready to dispatch'), run: actions.validate },
    dispatch: { label: t('Dispatch'), hint: t('Put it on the board'), run: actions.dispatch },
    reopen: { label: t('Reopen'), hint: t('Make it a draft again'), run: actions.reopen },
    dismiss: { label: t('Dismiss'), hint: t('Mark as up to date'), run: actions.keepAsIs },
    'open-task': { label: t('Open task'), run: (spec) => router.push(taskLink(spec.spec.dispatched_task_id!)) },
    complete: { label: t('Complete', { as: 'do it' }), hint: t('Without a check'), run: actions.markComplete },
    unlink: { label: t('Unlink'), run: actions.clearLink },
    'add-header': { label: t('Add header'), hint: t('Needed to validate and dispatch it'), run: actions.addHeader },
  };
  return { actions, steps, nextOf: useNextOf() };
}
