// What a card shows of its task's branch: how far the base branch has gone on,
// and the pull request. The server answers for the whole board at once.
import { computed } from 'vue';
import { api } from '../api/client';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import type { Pull } from '../task/notes';
import { useResource } from '../ui/resource';

export function useBranchFacts() {
  const tasks = useTaskStore();
  const workspace = useOpenWorkspaceStore();

  // Asked again when a task with a branch changes, and in another workspace. A
  // task that is done has moved the base branch of the others.
  const waiting = computed(() => tasks.tasks.filter((t) => t.status === 'waiting' || t.status === 'failed').map((t) => t.id + t.updated_at).sort().join());
  const done = computed(() => tasks.tasks.filter((t) => t.status === 'done').length);
  const branched = computed(() => tasks.tasks.filter((t) => t.branch_name).map((t) => t.id + t.status).sort().join());
  const here = () => workspace.id;

  const behind = useResource(
    async (signal) => (waiting.value ? (await api<{ behind: Record<string, number> | null }>('GET', inWorkspace('/tasks/behind'), undefined, signal)).behind ?? {} : {}),
    { reloadOn: [waiting, done], forgetOn: [here] },
  );
  const pulls = useResource(
    async (signal) => (branched.value ? (await api<{ pulls: Record<string, Pull> | null }>('GET', inWorkspace('/tasks/pulls'), undefined, signal)).pulls ?? {} : {}),
    { reloadOn: [branched], forgetOn: [here] },
  );
  // A card says nothing of what could not be found out; the open task does.
  return { behindOf: (id: string) => behind.data.value?.[id], pullOf: (id: string) => pulls.data.value?.[id] };
}
