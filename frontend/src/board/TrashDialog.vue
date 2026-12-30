<script setup lang="ts">
// The deleted tasks, which can come back until the server clears them away.
import type { TaskRecord } from '../api/types.gen';
import { t } from '../i18n';
import { ago, dateTime, instant, roughly } from '../lib/format';
import { useNow } from '../lib/useNow';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const tasks = useTaskStore();
const workspace = useOpenWorkspaceStore();
const now = useNow();

const deleted = useResource(
  async (signal) => (props.open ? await call('GET /tasks/deleted', { signal }) : []),
  { reloadOn: [() => props.open], forgetOn: [() => workspace.id] },
);
const restoring = useAction(async (task: TaskRecord) => {
  await tasks.send(task.id, call('PATCH /tasks/{id}', { id: task.id, body: { deleted: false } }));
  await deleted.reload();
}, { failed: t('The task was not restored.'), done: (_, task) => t('“{0}” was restored.', taskName(task)), key: (task) => task.id });
/** How long it can still come back. The server may keep it for good. */
const left = (task: TaskRecord) => (task.purge_at ? t('{0} left', roughly(instant(task.purge_at) - now.value)) : ago(task.deleted_at, now.value));
function dates(task: TaskRecord) {
  const [gone, until] = [dateTime(task.deleted_at, now.value), dateTime(task.purge_at, now.value)];
  return until ? t('Deleted {0}. Kept until {1}', gone, until) : t('Deleted {0}', gone);
}
</script>

<template>
  <AppDialog :open="open" title="Trash" @close="emit('close')">
    <LoadState :of="deleted" failed="The trash could not be loaded." :is-empty="(list) => !list.length">
      <template #default="{ value }">
        <ul class="rows trash">
          <li v-for="task in value" :key="task.id" class="row">
            <span class="row-title" :title="taskName(task)">{{ taskName(task) }}</span>
            <div class="row-end">
              <span class="row-meta" :title="dates(task)">{{ left(task) }}</span>
              <button type="button" class="btn quiet" :aria-label="t('Restore “{0}”', taskName(task))" :disabled="restoring.busy(task.id)" @click="restoring.run(task)">Restore</button>
            </div>
          </li>
        </ul>
      </template>
      <template #empty>The trash is empty.</template>
    </LoadState>
  </AppDialog>
</template>

<style scoped>
.trash {
  margin: 0;
  padding: 0;
  list-style: none;
}
.trash > .row {
  padding-inline: 0;
}
</style>
