// While an agent works, more changes than the task itself tells: its steps, its
// summary, the messages between agents. What is shown of them is loaded again
// meanwhile; see ui/keepFresh.ts.
import type { Task } from '../../api/types';

/** Whether something works on the task right now. */
export const isWorking = (task: Pick<Task, 'status'>) => task.status === 'in_progress' || task.status === 'committing';
