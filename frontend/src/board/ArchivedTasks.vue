<script setup lang="ts">
// The archive, below the tasks that are done. The server gives it in pages, the
// latest first, and only while it is open here.
import { computed, ref, shallowRef, watch } from 'vue';
import type { TaskPage } from '../api/types';
import { onReturn } from '../lib/connection';
import { count, plural } from '../lib/format';
import { getStored, setStored } from '../lib/storage';
import { ALL, useProjectsStore } from '../projects/projects';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { reason } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useBoardStore } from './board';
import TaskCard from './TaskCard.vue';

const PAGE = 25;
const WAIT_MS = 250;
const OPEN_KEY = 'wallfacer-show-archived';

const props = defineProps<{
  row?: boolean;
  /** The person has asked for it already. */
  opened?: boolean;
}>();

const tasks = useTaskStore();
const board = useBoardStore();
const workspace = useOpenWorkspaceStore();
const projects = useProjectsStore();

const open = ref(props.opened || getStored(OPEN_KEY) === 'true');
watch(open, (on) => setStored(OPEN_KEY, String(on)));

const page = shallowRef<TaskPage>();
const loading = ref(false);
const error = ref('');
const shown = computed(() => page.value?.tasks ?? []);

let asked = 0;
async function load(more = false) {
  const mine = ++asked;
  loading.value = true;
  // A reload brings as many as are on the screen.
  const limit = more ? PAGE : Math.min(200, Math.max(PAGE, shown.value.length));
  const query = {
    limit, before: (more && page.value?.next) || undefined, q: board.filter.trim() || undefined,
    project: projects.view === ALL ? undefined : projects.view || 'first',
  };
  try {
    const got = await call('GET /tasks/archived', { query });
    if (mine !== asked) return;
    page.value = more ? { ...got, tasks: [...shown.value, ...got.tasks] } : got;
    error.value = '';
  } catch (e) {
    if (mine === asked) error.value = reason(e);
  } finally {
    if (mine === asked) loading.value = false;
  }
}

watch(() => workspace.id, () => {
  asked++; // what is on its way belongs to the other workspace
  page.value = undefined;
  error.value = '';
  loading.value = false;
});
onReturn(() => { if (open.value && error.value) void load(); });
const archive = { data: page, error, loading, reload: () => load() };
watch([open, () => workspace.id, () => board.filter.trim(), () => tasks.archiveChanges, () => projects.view], ([on], before, onCleanup) => {
  if (!on) return;
  // Several tasks may be archived at once, and the filter follows every key.
  const timer = setTimeout(() => { void load(); }, before[0] ? WAIT_MS : 0);
  onCleanup(() => clearTimeout(timer));
}, { immediate: true });
</script>

<template>
  <section class="archived" aria-label="Archived tasks">
    <button type="button" class="btn quiet archived__toggle" :aria-expanded="open" @click="open = !open">
      <AppIcon :name="open ? 'chevron-down' : 'chevron-right'" :size="12" />
      Archived tasks<template v-if="open && page"> · {{ count(page.total) }}</template>
    </button>
    <template v-if="open">
      <LoadState :of="archive" failed="The archive could not be loaded." :is-empty="(p) => !p.tasks.length">
        <TaskCard v-for="task in shown" :key="task.id" :task="task" :row="row" :in-column="!row" />
        <template #empty><p class="archived__say">{{ board.filtered ? 'No archived task matches the filter.' : 'No task is archived.' }}</p></template>
      </LoadState>
      <button v-if="page?.next" type="button" class="btn quiet" :disabled="loading" @click="load(true)">
        Show more ({{ plural(page.total - shown.length, 'task') }} left)
      </button>
    </template>
  </section>
</template>

<style scoped>
.archived {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.archived__toggle {
  align-self: flex-start;
}
.archived__say {
  margin: 0;
  padding: 0 4px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
