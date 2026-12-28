// What has happened to a task, as the server has written it down. An entry never changes, so
// only those that came after the last one are asked for.
import { api } from '../../api/client';
import type { TaskEvent, TaskEventsPage } from '../../api/types';
import { useResource, type Resource } from '../../ui/resource';

/** at is the address of the task; it is asked again when one of the sources in reloadOn changes. */
export function useHistory(at: string, reloadOn: (() => unknown)[]): Resource<TaskEvent[]> {
  let have: TaskEvent[] = [];
  return useResource(async (signal) => {
    let all = have;
    for (let more = true; more;) {
      const page = await api<TaskEventsPage>('GET', `${at}/events?after=${all.at(-1)?.id ?? 0}&limit=1000`, undefined, signal);
      if (page.events?.length) all = [...all, ...page.events];
      more = page.has_more;
    }
    have = all;
    return all;
  }, { reloadOn });
}
