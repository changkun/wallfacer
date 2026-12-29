// What comes next for a spec: the one step that is offered first, and why.
// Whether it can be dispatched is what the server says.
import type { TaskRecord } from '../api/types';
import { TASK_STATUS } from '../lib/labels';
import type { Spec } from '../stores/specs';
import { listed } from './dispatch';

export type Step = 'validate' | 'dispatch' | 'reopen' | 'open-task' | 'unlink' | 'add-header';

export interface Next {
  /** Null for one that only the person can do. */
  step: Step | null;
  /** For a tooltip, what the button does. */
  hint?: string;
  /** Beside the status: what the matter is, or what speaks against the step. */
  reason?: string;
}

/** What Reopen does. */
const REOPEN = 'Make it a draft again, to build it anew';

interface Around {
  /** Null when it was deleted, and undefined while that is not known. */
  task: TaskRecord | null | undefined;
  /** The titles of the specs that the server says come first. */
  waitsFor: string[];
  /** The code has changed since it was complete. */
  outdated: boolean;
}

export function nextFor(spec: Spec, { task, waitsFor, outdated }: Around): Next | null {
  const { status, doc, dispatched_task_id: linked } = spec.spec;
  if (doc) return { step: 'add-header', hint: 'Needed to validate and dispatch it' };
  switch (status) {
    case 'archived': return null;
    case 'complete': return outdated ? { step: 'reopen', hint: REOPEN } : null;
    case 'stale': return { step: 'reopen', hint: REOPEN };
    case 'testing': return task ? { step: 'open-task', reason: 'Check the work against the spec.' } : null;
    case 'vague': return { step: null, reason: 'Describe what to build and how to test it.' };
    case 'drafted': return { step: 'validate', hint: 'Mark it as ready to dispatch' };
    default:
  }
  if (linked) return task === null ? { step: 'unlink', reason: 'Its task was deleted.' } : { step: 'open-task', reason: task && `Task: ${TASK_STATUS[task.status].label.toLowerCase()}` };
  if (!spec.dispatchable) return null;
  return {
    step: 'dispatch', hint: spec.is_leaf ? 'Create a task from it (D)' : 'Create tasks from its sub-specs (D)',
    reason: waitsFor.length ? `Depends on ${listed(waitsFor)}, not complete and not dispatched.` : undefined,
  };
}
