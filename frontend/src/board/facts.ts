// What a card shows of its task's branch: how far the base branch has gone on,
// and what holds up its pull request. The server answers for the whole board at once.
import { computed } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { TasksToLookAt } from '../api/types.gen';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useShippingStore } from '../shipping/state';
import { useResource } from '../ui/resource';

export function useBranchFacts() {
  const tasks = useTaskStore();
  const workspace = useOpenWorkspaceStore();

  // Asked again when a task with a branch changes, and in another workspace. A
  // task that is done has moved the base branch of the others.
  const waiting = computed(() => tasks.tasks.filter((t) => t.status === 'waiting' || t.status === 'failed').map((t) => t.id + t.updated_at).sort().join());
  const done = computed(() => tasks.tasks.filter((t) => t.status === 'done').length);
  const here = () => workspace.id;

  const behind = useResource(
    async (signal) => (waiting.value ? (await api<{ behind: Record<string, number> | null }>('GET', inWorkspace('/tasks/behind'), undefined, signal)).behind ?? {} : {}),
    { reloadOn: [waiting, done], forgetOn: [here] },
  );
  const asks = computed(() => (workspace.state?.workspace.look_at.length ? waiting.value : ''));
  const look = useResource(
    async (signal) => (asks.value ? (await api<Full<TasksToLookAt>>('GET', inWorkspace('/tasks/to-look-at'), undefined, signal)).files : {}),
    { reloadOn: [asks], forgetOn: [here] },
  );
  // A card says nothing of what could not be found out; the open task does.
  return { behindOf: (id: string) => behind.data.value?.[id], lookOf: (id: string) => look.data.value?.[id], pullOf: useShippingStore().pullOf };
}
