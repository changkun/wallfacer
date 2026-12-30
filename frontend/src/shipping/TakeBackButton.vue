<script setup lang="ts">
// Undoes the work of the task that a branch fails because of.
import { t } from '../i18n';
import { useTaskStore } from '../stores/tasks';
import { useTaskActions } from '../task/actions';
import { useAction } from '../ui/action';

const props = defineProps<{ id: string }>();
const emit = defineEmits<{ done: [] }>();
const tasks = useTaskStore();
const actions = useTaskActions();

// The task may be in the archive, which the page does not have.
const taking = useAction(async () => {
  const task = await tasks.load(props.id);
  if (!task) throw new Error(t('This task was deleted.'));
  if (await actions.run(task, 'take-back')) emit('done');
}, { failed: t('The task was not reverted.') });
</script>

<template>
  <button type="button" class="btn quiet" title="Undo the changes of this task" :disabled="taking.busy()" @click="taking.run()">Revert</button>
</template>
