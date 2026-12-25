// Where the accepted work of the open workspace is. The page, the cards and the dot
// beside a branch read the same answer, which GitHub changes without telling: whoever shows
// it asks again now and then.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import { api } from '../api/client';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useResource } from '../ui/resource';
import { factOf, type Coming, type Fact, type Page } from './facts';

const NOTHING: Page = { repositories: [], coming: [], others: [], others_total: 0 };

export interface TaskPull { pull: NonNullable<Coming['pull']>; fact: Fact }

export const useShippingStore = defineStore('shipping', () => {
  const workspace = useOpenWorkspaceStore();
  const tasks = useTaskStore();
  // A task that is accepted, lands or is taken back changes the answer.
  const states = computed(() => tasks.tasks.map((t) => `${t.id}:${t.status}`).join());
  const page = useResource(
    (signal) => (workspace.folders.length ? api<Page>('GET', inWorkspace('/shipping'), undefined, signal) : Promise.resolve(NOTHING)),
    { reloadOn: [states, () => workspace.foldersKey], forgetOn: [() => workspace.id] },
  );
  /**
   * The open pull request of a task, with what holds it up. Of several it is the
   * one that is farthest from its branch, because the task waits for that.
   */
  function pullOf(id: string): TaskPull | undefined {
    const { coming = [], repositories = [] } = page.data.value ?? {};
    const work = coming.findLast((c) => c.pull && c.task?.id === id);
    if (!work?.pull) return undefined;
    const branch = repositories.find((r) => r.name === work.repository)?.branch ?? 'its branch';
    return { pull: work.pull, fact: factOf({ pull: work.pull, place: 0 }, branch) };
  }
  // Its parts are refs, which the store would take out.
  return { page: markRaw(page), pullOf };
});
