// What comes next for a spec: the one step that is offered first, and why.
// Whether it can be dispatched is what the server says.
import type { TaskRecord } from '../api/types';
import type { Spec } from '../stores/specs';
import { listed } from './dispatch';

export type Step = 'validate' | 'dispatch' | 'reopen' | 'open-task' | 'add-header';

export interface Next {
  /** Null for one that only the person can do. */
  step: Step | null;
  /** For a tooltip, and in words where there is no step. */
  why: string;
  /** What speaks against it. */
  doubt?: string;
}

/**
 * The task is null when it was deleted, and undefined while that is not known.
 * waitsFor holds the titles of the specs that the server says come first.
 */
export function nextFor(spec: Spec, task: TaskRecord | null | undefined, waitsFor: string[]): Next | null {
  const { status, doc, dispatched_task_id: linked } = spec.spec;
  if (doc) return { step: 'add-header', why: 'With a header it can be validated and dispatched' };
  switch (status) {
    case 'archived': case 'complete': return null;
    case 'stale': return { step: 'reopen', why: 'The code has moved on. Update the spec and validate it again' };
    case 'testing': return task ? { step: 'open-task', why: 'See whether the work is what the spec says' } : null;
    case 'vague': return { step: null, why: 'Say what should happen and how to tell that it is done.' };
    case 'drafted': return { step: 'validate', why: 'It says what should happen and how to tell that it is done' };
    default:
  }
  // The link to a deleted task is cleared where the task is named.
  if (linked) return task === null ? null : { step: 'open-task', why: 'Follow the work' };
  if (!spec.dispatchable) return null;
  return {
    step: 'dispatch', why: spec.is_leaf ? 'Make it a task on the board (D)' : 'Make the specs under it tasks on the board (D)',
    doubt: waitsFor.length ? `${listed(waitsFor)} should come first, and ${waitsFor.length === 1 ? 'is' : 'are'} neither complete nor on the board.` : undefined,
  };
}
