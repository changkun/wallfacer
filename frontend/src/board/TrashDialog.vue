<script setup lang="ts">
// The deleted tasks, which can come back until the server clears them away.
import { api } from '../api/client';
import type { TaskRecord } from '../api/types';
import { ago, dateTime, until } from '../lib/format';
import { useNow } from '../lib/useNow';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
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
  async (signal) => (props.open ? await api<TaskRecord[] | null>('GET', inWorkspace('/tasks/deleted'), undefined, signal) ?? [] : []),
  { reloadOn: [() => props.open], forgetOn: [() => workspace.id] },
);
const restoring = useAction(async (task: TaskRecord) => {
  await tasks.send(task.id, api('PATCH', inWorkspace(`/tasks/${task.id}`), { deleted: false }));
  await deleted.reload();
}, { failed: 'The task was not restored.', done: (_, task) => `“${taskName(task)}” is back on the board.`, key: (task) => task.id });
</script>

<template>
  <AppDialog :open="open" title="Trash" description="Deleted tasks, which you can put back on the board." size="wide" @close="emit('close')">
    <LoadState :of="deleted" failed="The trash could not be loaded." :is-empty="(list) => !list.length">
      <template #default="{ value }">
        <ul class="card rows trash">
          <li v-for="task in value" :key="task.id" class="row">
            <div class="row-main">
              <span class="row-title" :title="taskName(task)">{{ taskName(task) }}</span>
              <span class="row-meta">
                <span :title="dateTime(task.deleted_at, now)">Deleted {{ ago(task.deleted_at, now) }}</span>
                <template v-if="task.purge_at"> · <span :title="dateTime(task.purge_at, now)">gone for good {{ until(task.purge_at, now) }}</span></template>
              </span>
            </div>
            <div class="row-end">
              <button type="button" class="btn quiet" :aria-label="`Restore “${taskName(task)}”`" :disabled="restoring.busy(task.id)" @click="restoring.run(task)">Restore</button>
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
</style>
