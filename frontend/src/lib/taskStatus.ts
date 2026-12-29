// What the status of a task means, for a task of this computer and one of a team alike.
import type { TaskStatus } from '../api/types.gen';

/** Whether something works on the task right now. */
export const isWorking = ({ status }: { status: TaskStatus }) => status === 'in_progress' || status === 'committing';

/** Whether nobody has to do anything any more. A task that has failed can go on. */
export const isOver = ({ status }: { status: TaskStatus }) => status === 'done' || status === 'cancelled';
