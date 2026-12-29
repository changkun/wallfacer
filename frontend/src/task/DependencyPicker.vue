<script setup lang="ts">
// The tasks of the open workspace that a task waits for.
import { computed, watch } from 'vue';
import { useTaskStore } from '../stores/tasks';
import { dependencies, taskName } from './dependencies';
import TaskPicker from './TaskPicker.vue';

const props = defineProps<{
  /** The task itself, which cannot wait for itself. */
  not?: string;
}>();
const chosen = defineModel<string[]>({ required: true });
const open = defineModel<boolean>('open', { default: false });

const tasks = useTaskStore();
watch(chosen, (ids) => {
  for (const id of ids) tasks.load(id).catch(() => { /* The list shows the ID. */ });
}, { immediate: true });
const others = computed(() => tasks.tasks.filter((t) => t.id !== props.not && t.kind !== 'routine').map((t) => ({ id: t.id, name: taskName(t), status: t.status })));
</script>

<template>
  <TaskPicker v-model="chosen" v-model:open="open" :chosen="dependencies({ depends_on: chosen }, tasks.find)" :tasks="others" />
</template>
