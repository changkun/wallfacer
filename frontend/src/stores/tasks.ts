// The tasks of the open workspace. The server's stream keeps the ones that are
// not archived in step; one that a page asks for by its ID is loaded whatever
// has become of it, and kept in step from then on.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';
import { ApiError } from '../api/client';
import type { Task, TaskRecord } from '../api/types';
import { asSeen, isPart } from '../task/parts';
import { byTakenBack } from '../task/takeBack';
import { reason } from '../ui/action';
import { call } from './call';
import { useOpenWorkspaceStore } from './openWorkspace';

export const useTaskStore = defineStore('tasks', () => {
  /** Every task that is not archived. */
  const tasks = ref<Task[]>([]);
  /** The parts of the tasks, which are not among them. */
  const parts = ref(new Map<string, Task>());
  /** Those that count, in the order of the plan. */
  const partsOf = (lead: string) => [...parts.value.values()].filter((p) => p.part?.lead === lead && !p.part.dropped).sort((a, b) => a.position - b.position);
  /** Whether the list has arrived; until then an empty one says nothing. */
  const loaded = ref(false);
  /** Why the list could not be loaded, or ''. */
  const error = ref('');

  // Archived tasks that something has asked for or that were on the board
  // before. Null is a task that does not exist.
  const others = ref(new Map<string, TaskRecord | null>());

  const byId = computed(() => new Map(tasks.value.map((t) => [t.id, t])));
  /** For takenBackBy, which every finished card asks. */
  const takingBack = computed(() => byTakenBack(tasks.value));

  /** The task; null when there is none, undefined while that is not known. See load. */
  function find(id: string): TaskRecord | null | undefined {
    return byId.value.get(id) ?? parts.value.get(id) ?? others.value.get(id);
  }

  const turnsAlone = () => useOpenWorkspaceStore().state?.workspace.turns_alone ?? 0;

  // An answer is as old as its request. What the stream has brought since then
  // is newer, and what was asked in another workspace is of no use.
  let change = 0;
  let workspace = 0;
  let lastRefresh = 0;
  const changedAt = new Map<string, number>();
  const note = (id: string) => { changedAt.set(id, ++change); };

  function keep(is: TaskRecord) {
    if (isPart(is)) {
      parts.value.set(is.id, is);
      return;
    }
    const task = asSeen(is, turnsAlone());
    const at = tasks.value.findIndex((t) => t.id === task.id);
    // One from the trash can be looked at, but is not on the board.
    if (task.archived || task.deleted_at) {
      if (at >= 0) tasks.value.splice(at, 1);
      others.value.set(task.id, task);
      return;
    }
    others.value.delete(task.id);
    if (at >= 0) tasks.value[at] = task;
    else tasks.value.push(task);
  }

  /** Grows whenever a task enters or leaves the archive, whose whole content only the server knows. */
  const archiveChanges = ref(0);

  /** The task as the server has it now. */
  function put(task: Task) {
    if (!!task.archived !== !!find(task.id)?.archived) archiveChanges.value++;
    note(task.id);
    keep(task);
  }

  function remove(id: string) {
    if (find(id)?.archived) archiveChanges.value++;
    note(id);
    tasks.value = tasks.value.filter((t) => t.id !== id);
    parts.value.delete(id);
    others.value.set(id, null);
  }

  /** The whole list as the server has it now. An answer that is still on its way is older. */
  function replace(list: Task[]) {
    lastRefresh++;
    show(list);
  }

  function show(list: Task[]) {
    tasks.value = list.filter((t) => !t.archived).map((t) => asSeen(t, turnsAlone()));
    loaded.value = true;
    error.value = '';
  }

  /** All parts of the tasks in the list as the server has them now. */
  function replaceParts(list: Task[]) {
    parts.value = new Map(list.map((p) => [p.id, p]));
  }

  /** Shows a change at once; what the server says next takes its place. */
  function patch(id: string, change: Partial<Task>) {
    const at = tasks.value.findIndex((t) => t.id === id);
    if (at >= 0) tasks.value[at] = { ...tasks.value[at], ...change };
  }

  function clear() {
    workspace++;
    tasks.value = [];
    parts.value = new Map();
    others.value = new Map();
    loaded.value = false;
    error.value = '';
    loading.clear();
  }
  // At once, so that no task is shown or changed in a workspace that is not its own.
  watch(() => useOpenWorkspaceStore().id, clear, { flush: 'sync' });

  async function refresh(): Promise<void> {
    const [mine, asked, here] = [++lastRefresh, change, workspace];
    const current = () => mine === lastRefresh && here === workspace;
    let list: Task[];
    try {
      list = await call('GET /tasks');
    } catch (e) {
      if (current()) error.value = reason(e);
      return;
    }
    if (!current()) return;
    const newer = (id: string) => (changedAt.get(id) ?? 0) > asked;
    show([...list.filter((t) => !newer(t.id)), ...tasks.value.filter((t) => newer(t.id))]);
  }

  /** Waits for a request that answers with the task and shows the answer, unless something newer has come. */
  async function send(id: string, request: Promise<Task>): Promise<Task> {
    const [asked, here] = [change, workspace];
    const task = await request;
    if (here === workspace && (changedAt.get(id) ?? 0) <= asked) put(task);
    return task;
  }

  const loading = new Map<string, Promise<TaskRecord | null>>();

  /** Asks the server for a task that is not known yet, and answers null when there is none. */
  function load(id: string): Promise<TaskRecord | null> {
    const known = find(id);
    if (known !== undefined) return Promise.resolve(known);
    const asked = loading.get(id);
    if (asked) return asked;
    const request = ask(id).finally(() => { if (loading.get(id) === request) loading.delete(id); });
    loading.set(id, request);
    return request;
  }

  async function ask(id: string): Promise<TaskRecord | null> {
    const here = workspace;
    let task: TaskRecord | null = null;
    try {
      task = await call('GET /tasks/{id}', { id });
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 404)) throw e;
    }
    if (here !== workspace) return task;
    // It was not known then, so that what is known of it now has come meanwhile.
    const newer = find(id);
    if (newer !== undefined) return newer;
    if (task) keep(task);
    else others.value.set(id, null);
    return task;
  }

  return { tasks, loaded, error, takingBack, archiveChanges, find, partsOf, load, send, put, remove, replace, replaceParts, patch, refresh };
});
