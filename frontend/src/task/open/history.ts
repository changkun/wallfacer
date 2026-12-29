// What has happened to a task, as the server has written it down. An entry never changes, so
// only those that came after the last one are asked for.
import type { TaskEvent } from '../../api/types';
import { call } from '../../stores/call';
import { here } from '../../stores/openWorkspace';
import { useResource, type Resource } from '../../ui/resource';

/** It is asked again when one of the sources in reloadOn changes. */
export function useHistory(id: string, reloadOn: (() => unknown)[]): Resource<TaskEvent[]> {
  const within = here();
  return useResource(async (signal, have: TaskEvent[] = []) => {
    let all = have;
    for (let more = true; more;) {
      const page = await call('GET /tasks/{id}/events', { within, id, query: { after: all.at(-1)?.id ?? 0, limit: 1000 }, signal });
      if (page.events.length) all = [...all, ...page.events];
      more = page.has_more;
    }
    return all;
  }, { reloadOn });
}
