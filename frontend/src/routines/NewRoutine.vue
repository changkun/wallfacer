<script setup lang="ts">
// Writes a new routine: the window of a new task, which repeats. What is written there is one
// draft, so a text that was begun as a task is here too.
import { onScopeDispose } from 'vue';
import NewTaskDialog from '../task/NewTaskDialog.vue';
import { useNewTaskStore } from '../task/newTask';
import { ME } from '../team/form';

const props = defineProps<{ /** What it begins with, such as an example. */ prompt?: string }>();
const emit = defineEmits<{ close: [] }>();

const draft = useNewTaskStore();
const before = { who: draft.who, begin: draft.form.begin, prompt: draft.form.prompt };
draft.who = ME;
draft.form.begin = 'repeat';
if (props.prompt) draft.form.prompt = props.prompt;

// The next new task is one again, and an example takes no draft away, whether it was added or not used.
onScopeDispose(() => {
  if (draft.who === ME) draft.who = before.who;
  if (draft.form.begin === 'repeat') draft.form.begin = before.begin;
  if (props.prompt && ['', props.prompt].includes(draft.form.prompt)) draft.form.prompt = before.prompt;
});
</script>

<template>
  <NewTaskDialog open @close="emit('close')" />
</template>
