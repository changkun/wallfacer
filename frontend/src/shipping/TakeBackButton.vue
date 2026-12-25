<script setup lang="ts">
// Undoes the work of the task that a branch fails because of.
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
  if (!task) throw new Error('This task was deleted.');
  if (await actions.run(task, 'take-back')) emit('done');
}, { failed: 'The work was not taken back.' });
</script>

<template>
  <button type="button" class="btn quiet" title="Undo what this task has changed" :disabled="taking.busy()" @click="taking.run()">Take back</button>
</template>
