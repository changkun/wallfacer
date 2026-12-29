// What another agent has written down about the work of a task, or of its tests.
import { shallowRef, watch } from 'vue';
import type { Task } from '../../api/types';
import type { TaskOversight } from '../../api/types.gen';
import { call } from '../../stores/call';
import { keepFresh } from '../../ui/keepFresh';
import { useResource } from '../../ui/resource';

export function useSummary(task: () => Task, of: 'work' | 'tests') {
  const resource = keepFresh(useResource(
    (signal) => call('GET /tasks/{id}/oversight', { id: task().id, query: { phase: of === 'tests' ? 'test' : undefined }, signal }),
    { reloadOn: [() => task().updated_at] },
  ), (shown) => ['pending', 'generating'].includes(shown?.status ?? ''));
  // The one that is there stays while the next one is written.
  const last = shallowRef<TaskOversight>();
  watch(resource.data, (now) => { if (now?.status === 'ready') last.value = now; });
  return { resource, last };
}
