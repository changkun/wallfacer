// What comes next for a spec: a sentence, and the one step that is offered
// first. Whether it can be dispatched is what the server says.
import type { TaskRecord } from '../api/types';
import type { Spec } from '../stores/specs';

export type Step = 'validate' | 'dispatch' | 'reopen' | 'open-task' | 'open-chat' | 'add-header';

export interface Next {
  text: string;
  step?: Step;
}

/** The task is null when it was deleted, and undefined while that is not known. */
export function nextFor(spec: Spec, task: TaskRecord | null | undefined): Next | null {
  const { status, doc, dispatched_task_id: linked } = spec.spec;
  if (doc) return { text: 'This file has no spec header, so it is shown as a document. With one it can be validated and dispatched.', step: 'add-header' };
  switch (status) {
    case 'archived': return null;
    case 'complete': return { text: 'Review the finished work. Archive the spec when it is no longer needed.' };
    case 'stale': return { text: 'The code has moved on. Reopen the spec as a draft, update it, and validate it again.', step: 'reopen' };
    case 'testing': return { text: 'The work is compared with the spec. Check the result on its task.', step: task ? 'open-task' : undefined };
    case 'vague': return { text: 'Describe in the chat what should happen and how to tell that it is done.', step: 'open-chat' };
    case 'drafted': return { text: 'Review the scope and how to tell that it is done, then validate the spec.', step: 'validate' };
    default:
  }
  if (linked && task === null) return { text: 'Clear the link to the deleted task, then dispatch the spec again.' };
  if (linked) return { text: 'Follow the work on its task.', step: 'open-task' };
  const open = spec.blocked_by?.length ?? 0;
  if (spec.dispatchable && open) {
    return { text: `Dispatch ${open === 1 ? 'the spec' : `the ${open} specs`} it waits for first. ${open === 1 ? 'It is' : 'They are'} not complete and ${open === 1 ? 'has' : 'have'} no task.`, step: 'dispatch' };
  }
  if (spec.dispatchable) return { text: spec.is_leaf ? 'Dispatch the spec to make it a task on the board.' : 'Dispatch the specs under this one to make them tasks on the board.', step: 'dispatch' };
  return { text: 'Follow the specs under this one. They cannot be dispatched together, because some are started, finished or not ready.' };
}
