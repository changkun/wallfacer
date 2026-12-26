<script setup lang="ts">
// Writes a new task. Closing keeps what was written for the next time.
import { computed, ref } from 'vue';
import AppDialog from '../ui/AppDialog.vue';
import { hint } from '../ui/shortcuts';
import { useNewTaskStore } from './newTask';
import TaskForm from './TaskForm.vue';

defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const task = useNewTaskStore();
const fields = ref<InstanceType<typeof TaskForm> | null>(null);

const problem = computed(() => task.problem || fields.value?.problem || '');
async function add() {
  if (!problem.value && await task.add()) emit('close');
}
</script>

<template>
  <AppDialog :open="open" title="New task" size="wide" :initial-focus="() => fields?.prompt()" @close="emit('close')">
    <TaskForm ref="fields" v-model="task.form" @submit="add" />
    <template #foot>
      <button v-if="!task.untouched" type="button" class="btn ghost" @click="task.clear(); fields?.focus()">Clear</button>
      <p class="new-task__error" role="alert">{{ task.error }}</p>
      <button type="button" class="btn ghost" @click="emit('close')">Close</button>
      <button type="button" class="btn" :disabled="!!problem || task.busy" :title="problem || hint('submit')" @click="add">
        {{ task.busy ? 'Adding…' : task.label }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.new-task__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
