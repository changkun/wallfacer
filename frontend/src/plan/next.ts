// What comes next for a spec: the one step that is offered first, and why.
// Whether it can be dispatched is what the server says.
import type { TaskRecord } from '../api/types';
import type { Spec } from '../stores/specs';
import { listed } from './dispatch';

export type Step = 'validate' | 'dispatch' | 'reopen' | 'open-task' | 'add-header';

export interface Next {
  /** Null for one that only the person can do. */
  step: Step | null;
  /** For a tooltip, where the button does not say it, and in words where there is no step. */
  why?: string;
  /** What speaks against it. */
  doubt?: string;
}

/**
 * The task is null when it was deleted, and undefined while that is not known.
 * waitsFor holds the titles of the specs that the server says come first.
 */
export function nextFor(spec: Spec, task: TaskRecord | null | undefined, waitsFor: string[]): Next | null {
  const { status, doc, dispatched_task_id: linked } = spec.spec;
  if (doc) return { step: 'add-header', why: 'Needed to validate and dispatch it' };
  switch (status) {
    case 'archived': case 'complete': return null;
    case 'stale': return { step: 'reopen', why: 'The code has changed. Update the spec' };
    case 'testing': return task ? { step: 'open-task', why: 'Check the work against the spec' } : null;
    case 'vague': return { step: null, why: 'Describe what to build and how to test it.' };
    case 'drafted': return { step: 'validate', why: 'Mark it as ready to dispatch' };
    default:
  }
  // The link to a deleted task is cleared where the task is named.
  if (linked) return task === null ? null : { step: 'open-task' };
  if (!spec.dispatchable) return null;
  return {
    step: 'dispatch', why: spec.is_leaf ? 'Create a task from it (D)' : 'Create tasks from its sub-specs (D)',
    doubt: waitsFor.length ? `Depends on ${listed(waitsFor)}, not complete and not dispatched.` : undefined,
  };
}
