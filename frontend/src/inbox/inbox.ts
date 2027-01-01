// What waits for the person in all of their workspaces. The page Inbox lists it and the navigation
// counts it, from the same answer. The server decides what is in it.
import { defineStore } from 'pinia';
import { computed, markRaw, onScopeDispose, watch } from 'vue';
import type { InboxItem } from '../api/types.gen';
import { useProductionNews } from '../production/news';
import { useShippingStore } from '../shipping/state';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import { isWorking } from '../lib/taskStatus';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';
import { useToldStore } from './told';

/** The tasks of the open workspace can change many times in a moment. */
const LEAST_MS = 1000;
/** Nobody hears of all that comes up in a workspace that is not open. */
const EVERY_MS = 60_000;

export const useInboxStore = defineStore('inbox', () => {
  const tasks = useTaskStore();
  const workspaces = useWorkspacesStore();
  const production = useProductionNews();
  const told = useToldStore();
  const { page: shipping } = useShippingStore();

  let asked = Date.now();
  const inbox = useResource((signal) => call('GET /api/inbox', { signal }));

  let later: ReturnType<typeof setTimeout> | undefined;
  function reload() {
    clearTimeout(later);
    later = undefined;
    asked = Date.now();
    return inbox.reload();
  }
  const soon = () => { later ??= setTimeout(() => { void reload(); }, Math.max(0, asked + LEAST_MS - Date.now())); };
  onScopeDispose(() => clearTimeout(later));

  // The steps of a task at work change all the time, and only a remark about it is for the person.
  const standing = computed(() => tasks.tasks.map((t) => (
    [t.id, t.status, isWorking(t) ? t.remarks?.filter((r) => r.unread).length : t.updated_at].join(' '))).join());
  const elsewhere = computed(() => JSON.stringify(workspaces.counts));
  watch([standing, elsewhere, () => production.changes, () => told.changes, () => shipping.data.value], soon);
  useWhileSeen(reload, EVERY_MS);

  const items = computed<InboxItem[]>(() => inbox.data.value?.items ?? []);
  // Its parts are refs, which the store would take out.
  return { inbox: markRaw(inbox), items, count: computed(() => items.value.length), reload };
});
