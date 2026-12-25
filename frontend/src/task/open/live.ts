// While an agent works, more changes than the task itself tells: its steps, its
// summary, the messages between agents. What is shown of them is loaded again
// every few seconds, as long as somebody can see the page.
import { onScopeDispose } from 'vue';
import type { Task } from '../../api/types';
import type { Resource } from '../../ui/resource';

const EVERY_MS = 4000;

/** Whether something works on the task right now. */
export const isWorking = (task: Pick<Task, 'status'>) => task.status === 'in_progress' || task.status === 'committing';

export function keepFresh<T>(resource: Resource<T>, active: (shown: T | undefined) => boolean): Resource<T> {
  const timer = setInterval(() => {
    if (active(resource.data.value) && !document.hidden && !resource.loading.value) void resource.reload();
  }, EVERY_MS);
  onScopeDispose(() => clearInterval(timer));
  return resource;
}
