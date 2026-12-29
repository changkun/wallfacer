// To accept the work of a task for a pull request, where it would land in another way: one entry
// in the menu of the open task.
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import type { Task } from '../../api/types';
import type { TaskPullRequests } from '../../api/types.gen';
import { waitsForHost } from '../../landing/line';
import { useResource } from '../../ui/resource';
import type { MenuItem } from '../../ui/AppMenu.vue';
import { ACCEPT, hasWork, useTaskActions } from '../actions';
import { notConnected } from '../issues';
import { loadPulls } from '../pull';

const NONE: TaskPullRequests = { repositories: [], offered: false };

export function useOpenPull(task: () => Task) {
  const router = useRouter();
  const actions = useTaskActions();
  const isPossible = () => task().status === 'waiting' && !!task().branch_name && hasWork(task()) && !waitsForHost(task());
  const pull = useResource<TaskPullRequests | 'not connected'>(async (signal) => {
    if (!isPossible()) return NONE;
    try {
      return await loadPulls(task().id, signal);
    } catch (e) {
      if (notConnected(e)) return 'not connected';
      throw e;
    }
  }, { reloadOn: [() => task().branch_name, isPossible] });

  const entry = computed((): (MenuItem<'pull'> & { run: () => unknown }) | null => {
    const item = { id: 'pull' as const, label: ACCEPT.pull.label, icon: ACCEPT.pull.icon };
    if (!isPossible()) return null;
    if (pull.error.value) return { ...item, hint: `Not loaded. ${pull.error.value}`, run: pull.reload };
    if (pull.data.value === 'not connected') return { ...item, hint: 'Connect GitHub', run: () => router.push('/settings?tab=github') };
    return pull.data.value?.offered ? { ...item, run: () => actions.run(task(), 'done', { pull_request: true }) } : null;
  });
  return { entry };
}
