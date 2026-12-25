// Keeps the tasks on screen in step with the server: the stream of changes, a
// fresh list whenever something may have been missed, and whether the server
// answers at all.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { ServerConfig, Task } from '../api/types';
import { useSse } from '../lib/useSse';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';

/** A short gap, as after a change of tabs, is no reason for an alarm. */
const GRACE_MS = 1000;

export function useLiveTasks() {
  const config = useConfigStore();
  const tasks = useTaskStore();

  function refetch() {
    if (config.folders.length) void tasks.refresh();
  }

  const { connected, connState } = useSse({
    url: '/api/tasks/stream',
    listeners: {
      // Another tab or program has opened another workspace; its tasks follow.
      workspace: (data) => {
        if ((data as { id: string }).id === config.workspaceId) return;
        tasks.clear();
        void config.load();
      },
      snapshot: (data) => tasks.replace(data as Task[]),
      'task-updated': (data) => tasks.put(data as Task),
      'task-deleted': (data) => tasks.remove((data as { id: string }).id),
      active_groups: (data) => config.setGroups(data as ServerConfig['active_groups']),
    },
    onStaleRestart: refetch,
  });

  const offline = ref(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  watch(connected, (now) => {
    clearTimeout(timer);
    if (now) offline.value = false;
    else timer = setTimeout(() => { offline.value = true; }, GRACE_MS);
  }, { immediate: true });

  // A browser may hold back the stream of a tab in the background.
  function onVisible() {
    if (document.visibilityState === 'visible') refetch();
  }
  onMounted(() => document.addEventListener('visibilitychange', onVisible));
  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisible);
    clearTimeout(timer);
  });

  return { connState, offline };
}
