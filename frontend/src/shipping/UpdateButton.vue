<script setup lang="ts">
// Brings what is new on a branch into the pull request of a task that waits for it.
import type { ShippingTask } from '../api/types.gen';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';

const props = defineProps<{ task: ShippingTask; branch: string }>();
const emit = defineEmits<{ updated: [] }>();

const updating = useAction(() => call('POST /tasks/{id}/sync', { id: props.task.id }), {
  failed: t('The pull request was not updated.'), done: t('“{0}” is being updated from {1}', props.task.title, props.branch),
});
async function update() {
  if (await updating.run()) emit('updated');
}
</script>

<template>
  <button type="button" class="btn quiet lead" :title="t('Merge {0} into the pull request', branch)" :disabled="updating.busy()" @click="update">Update</button>
</template>
