// What a card shows of its task's branch: how much it has changed, how far the base branch
// has gone on, and what holds up its pull request. The server answers for the whole board at once.
import { computed } from 'vue';
import type { ChangeSize, LookFile } from '../api/types.gen';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useShippingStore, type TaskPull } from '../shipping/state';
import { useResource } from '../ui/resource';
import { useBoardStore } from './board';

/** What a card is given about its task, which the task itself does not say. */
export interface Facts {
  /** How many commits the base branch is ahead. */
  behind?: number;
  /** The changes that a person looks at before they land. */
  look?: LookFile[];
  /** Its pull request, with what holds it up. */
  pull?: TaskPull;
  size?: ChangeSize;
}

export function useBranchFacts() {
  const tasks = useTaskStore();
  const workspace = useOpenWorkspaceStore();
  const board = useBoardStore();
  const shipping = useShippingStore();

  // Asked again when a task with a branch changes, and in another workspace. A
  // task that is done has moved the base branch of the others.
  const waiting = computed(() => tasks.tasks.filter((t) => t.status === 'waiting' || t.status === 'failed').map((t) => t.id + t.updated_at).sort().join());
  const done = computed(() => tasks.tasks.filter((t) => t.status === 'done').length);
  const here = () => workspace.id;

  const behind = useResource(
    async (signal) => (waiting.value ? (await call('GET /tasks/behind', { signal })).behind : {}),
    { reloadOn: [waiting, done], forgetOn: [here] },
  );
  const asks = computed(() => (workspace.state?.workspace.look_at.length ? waiting.value : ''));
  const look = useResource(
    async (signal) => (asks.value ? (await call('GET /tasks/to-look-at', { signal })).files : {}),
    { reloadOn: [asks], forgetOn: [here] },
  );
  // The work of a finished task does not change any more.
  const worked = computed(() => (board.view.shown.includes('size')
    ? tasks.tasks.filter((t) => t.worktree_paths).map((t) => t.id + (t.status === 'done' || t.status === 'cancelled' ? t.status : t.updated_at)).sort().join() : ''));
  const sizes = useResource(
    async (signal) => (worked.value ? (await call('GET /tasks/sizes', { signal })).sizes : {}),
    { reloadOn: [worked], forgetOn: [here] },
  );
  // A card says nothing of what could not be found out; the open task does.
  return (id: string): Facts => ({ behind: behind.data.value?.[id], look: look.data.value?.[id], pull: shipping.pullOf(id), size: sizes.data.value?.[id] });
}
