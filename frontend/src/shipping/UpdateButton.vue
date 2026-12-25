<script setup lang="ts">
// Brings what is new on a branch into the pull request of a task that waits for it.
import { api } from '../api/client';
import type { ShippingTask } from '../api/types.gen';
import { inWorkspace } from '../stores/openWorkspace';
import { useAction } from '../ui/action';

const props = defineProps<{ task: ShippingTask; branch: string }>();
const emit = defineEmits<{ updated: [] }>();

const updating = useAction(() => api('POST', inWorkspace(`/tasks/${props.task.id}/sync`)), {
  failed: 'The pull request was not updated.', done: `“${props.task.title}” gets what is new on ${props.branch}`,
});
async function update() {
  if (await updating.run()) emit('updated');
}
</script>

<template>
  <button type="button" class="btn quiet" :title="`Merge what is new on ${branch} into the pull request`" :disabled="updating.busy()" @click="update">Update</button>
</template>
