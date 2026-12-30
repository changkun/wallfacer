// How much of a project is done: its finished tasks, those in the archive too, of all that were not
// cancelled.
import { computed, type Ref } from 'vue';
import type { Placed } from '../board/placed';
import { projectNamed } from '../lib/links';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { useResource } from '../ui/resource';

export function useProgress(project: () => string, cards: Ref<Placed[]>) {
  const tasks = useTaskStore();
  // The board does not have those in the archive, and only their number is of interest.
  const archived = useResource(
    (signal) => call('GET /tasks/archived', { query: { project: projectNamed(project()), status: 'done', limit: '1' }, signal }),
    { reloadOn: [() => tasks.archiveChanges], forgetOn: [project] },
  );
  /** Nothing while it is not known, or while there is no task. */
  return computed(() => {
    const away = archived.data.value?.total;
    if (away === undefined || !tasks.loaded) return undefined;
    const counted = cards.value.map(({ task, team }) => task ?? team).filter((t) => t.status !== 'cancelled' && !('kind' in t && t.kind === 'routine'));
    const all = counted.length + away;
    return all ? { done: counted.filter((t) => t.status === 'done').length + away, of: all } : undefined;
  });
}
