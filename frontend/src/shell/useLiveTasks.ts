// Keeps the tasks on screen in step with the server: the stream of changes, and
// a fresh list whenever something may have been missed. The same stream tells
// whether the server answers at all.
import { onBeforeUnmount, onMounted, watch } from 'vue';
import type { ServerConfig, Task } from '../api/types';
import { onReturn, useConnection } from '../lib/connection';
import { useSse } from '../lib/useSse';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';

/** The server is most often on this computer, and somebody has just started it again. */
const LONGEST_WAIT_MS = 5000;

export function useLiveTasks() {
  const config = useConfigStore();
  const tasks = useTaskStore();

  function refetch() {
    if (config.folders.length) void tasks.refresh();
  }

  const { connState } = useSse({
    url: '/api/tasks/stream',
    maxDelay: LONGEST_WAIT_MS,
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

  watch(connState, useConnection().now, { immediate: true });
  // It may have been started with other settings.
  onReturn(() => { void config.load(); });

  // A browser may hold back the stream of a tab in the background.
  function onVisible() {
    if (document.visibilityState === 'visible') refetch();
  }
  onMounted(() => document.addEventListener('visibilitychange', onVisible));
  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', onVisible);
  });
}
