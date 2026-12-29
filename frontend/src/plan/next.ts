// What comes next for a spec: the one step that is offered first, and why.
// Whether it can be dispatched is what the server says.
import type { TaskRecord } from '../api/types';
import { TASK_STATUS } from '../lib/labels';
import type { Spec } from '../stores/specs';
import { listed } from './dispatch';

export type Step = 'validate' | 'dispatch' | 'reopen' | 'dismiss' | 'open-task' | 'complete' | 'unlink' | 'add-header';

export interface Next {
  /** Null for one that only the person can do. */
  step: Step | null;
  /** The other answer to the same question. */
  other?: Step;
  /** Beside the status: what the matter is, or what speaks against the step. */
  reason?: string;
}

interface Around {
  /** Null when it was deleted, and undefined while that is not known. */
  task: TaskRecord | null | undefined;
  /** The titles of the specs that the server says come first. */
  waitsFor: string[];
  /** The code has changed since it was complete. */
  outdated: boolean;
}

export function nextFor(spec: Spec, { task, waitsFor, outdated }: Around): Next | null {
  const { status, doc, dispatched_task_id: linked, testing_pending: unchecked } = spec.spec;
  if (doc) return { step: 'add-header' };
  switch (status) {
    case 'archived': return null;
    case 'complete': return outdated ? { step: 'reopen', other: 'dismiss' } : null;
    case 'stale': return { step: 'reopen' };
    case 'testing': return testing(!!task, unchecked);
    case 'vague': return { step: null, reason: 'Describe what to build and how to test it.' };
    case 'drafted': return { step: 'validate' };
    default:
  }
  if (linked) return task === null ? { step: 'unlink', reason: 'Its task was deleted.' } : { step: 'open-task', reason: task && `Task: ${TASK_STATUS[task.status].label.toLowerCase()}` };
  if (!spec.dispatchable) return null;
  return { step: 'dispatch', reason: waitsFor.length ? `Depends on ${listed(waitsFor)}, not complete and not dispatched.` : undefined };
}

/** With unchecked, the reason why no agent could compare the work with the spec, a person has to. */
function testing(hasTask: boolean, unchecked?: string | null): Next | null {
  if (!unchecked) return hasTask ? { step: 'open-task', reason: 'Check the work against the spec.' } : null;
  const reason = `The work could not be checked against the spec: ${unchecked}`;
  return hasTask ? { step: 'open-task', other: 'complete', reason } : { step: 'complete', reason };
}
