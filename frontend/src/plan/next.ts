// What comes next for a spec: the one step that is offered first, and why.
// Whether it can be dispatched is what the server says.
import type { TaskRecord } from '../api/types';
import { t } from '../i18n';
import { quoted } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import type { Spec } from '../stores/specs';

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
}

export function nextFor(spec: Spec, { task, waitsFor }: Around): Next | null {
  const { status, doc, dispatched_task_id: linked, testing_pending: unchecked } = spec.spec;
  if (doc) return { step: 'add-header' };
  switch (spec.state) {
    case 'archived':
    case 'complete': return null;
    // Nobody has said yet that it is outdated, so the other answer is possible too.
    case 'stale': return { step: 'reopen', other: status === 'complete' ? 'dismiss' : undefined };
    case 'testing': return testing(!!task, unchecked);
    case 'vague': return { step: null, reason: t('Describe what to build and how to test it.') };
    case 'drafted': return { step: 'validate' };
    default:
  }
  if (linked) return task === null ? { step: 'unlink', reason: t('Its task was deleted.') } : { step: 'open-task', reason: task && t('Task: {0}', TASK_STATUS[task.status].label.toLowerCase()) };
  if (!spec.dispatchable) return null;
  return { step: 'dispatch', reason: waitsFor.length ? t('Depends on {0}, not complete and not dispatched.', quoted(waitsFor)) : undefined };
}

/** How soon a step brings the work to its end, for those that a person can take now. */
const SOONEST: Partial<Record<Step, number>> = { complete: 0, 'open-task': 0, unlink: 1, dispatch: 2, validate: 3, reopen: 4 };

/**
 * Its place among what a person can go on with, or undefined where the spec waits for something
 * else: for its task, for another spec, or for its text.
 */
export function urgency(spec: Spec, next: Next | null): number | undefined {
  if (!next?.step || (next.step === 'dispatch' && next.reason) || (next.step === 'open-task' && spec.state !== 'testing')) return undefined;
  return SOONEST[next.step];
}

/** With unchecked, the reason why no agent could compare the work with the spec, a person has to. */
function testing(hasTask: boolean, unchecked?: string | null): Next | null {
  if (!unchecked) return hasTask ? { step: 'open-task', reason: t('Check the work against the spec.') } : null;
  const reason = t('The work could not be checked against the spec: {0}', unchecked);
  return hasTask ? { step: 'open-task', other: 'complete', reason } : { step: 'complete', reason };
}
