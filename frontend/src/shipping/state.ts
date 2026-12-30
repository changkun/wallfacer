// Where the accepted work of the open workspace is. The page, the cards and the dot
// beside a branch read the same answer, which GitHub changes without telling: whoever shows
// it asks again now and then.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useResource } from '../ui/resource';
import { factOf, type Coming, type Fact, type Page } from './facts';

const NOTHING: Page = { repositories: [], coming: [], others: [], others_total: 0 };

export interface TaskPull { pull: NonNullable<Coming['pull']>; fact: Fact }

export const useShippingStore = defineStore('shipping', () => {
  const workspace = useOpenWorkspaceStore();
  const tasks = useTaskStore();
  // A task that is accepted, lands or is taken back changes the answer.
  const states = computed(() => tasks.tasks.map(({ id, status }) => `${id}:${status}`).join());
  const page = useResource(
    (signal) => (workspace.folders.length ? call('GET /shipping', { signal }) : Promise.resolve(NOTHING)),
    { reloadOn: [states, () => workspace.foldersKey], forgetOn: [() => workspace.id] },
  );
  // The server names the one that is farthest from its branch last.
  const pulls = computed(() => {
    const { coming = [], repositories = [] } = page.data.value ?? {};
    const branches = new Map(repositories.map((r) => [r.name, r.branch]));
    return new Map<string, TaskPull>(coming.flatMap(({ pull, task, repository }) => (
      pull && task ? [[task.id, { pull, fact: factOf({ pull, place: 0 }, branches.get(repository) ?? t('its branch')) }]] : [])));
  });
  /**
   * The open pull request of a task, with what holds it up. Of several it is the
   * one that is farthest from its branch, because the task waits for that. It is the
   * same object until the server has said something else.
   */
  const pullOf = (id: string): TaskPull | undefined => pulls.value.get(id);
  // Its parts are refs, which the store would take out.
  return { page: markRaw(page), pullOf };
});
