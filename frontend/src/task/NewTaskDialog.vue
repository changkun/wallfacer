<script setup lang="ts">
// Writes a new task. Closing keeps what was written for the next time.
import { computed, ref } from 'vue';
import AppDialog from '../ui/AppDialog.vue';
import { hint } from '../ui/shortcuts';
import { ME } from '../team/form';
import { useTeamStore } from '../team/team';
import TeamTaskFields from '../team/TeamTaskFields.vue';
import WhoField from '../team/WhoField.vue';
import { useNewTaskStore } from './newTask';
import TaskForm from './TaskForm.vue';

defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const task = useNewTaskStore();
const team = useTeamStore();
const fields = ref<InstanceType<typeof TaskForm> | null>(null);
const forOthers = ref<InstanceType<typeof TeamTaskFields> | null>(null);
const text = () => (forOthers.value ? forOthers.value.element() : fields.value?.prompt());

const problem = computed(() => task.problem || fields.value?.problem || forOthers.value?.problem || '');
async function add() {
  if (!problem.value && await task.add()) emit('close');
}
</script>

<template>
  <AppDialog :open="open" :title="task.routine ? 'New routine' : 'New task'" size="wide" :initial-focus="text" @close="emit('close')">
    <WhoField v-if="team.board" v-model="task.who" class="new-task__who" :board="team.board" />
    <TaskForm v-if="task.who === ME" ref="fields" v-model="task.form" @submit="add" />
    <TeamTaskFields v-else-if="team.board" ref="forOthers" v-model="task.forOthers" :board="team.board" @submit="add" />
    <template #foot>
      <button v-if="!task.untouched" type="button" class="btn ghost" @click="task.clear(); text()?.focus()">Clear</button>
      <p class="new-task__error" role="alert">{{ task.error }}</p>
      <button type="button" class="btn" :disabled="!!problem || task.busy" :title="problem || hint('submit')" @click="add">
        {{ task.busy ? 'Adding…' : task.label }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.new-task__who {
  margin-bottom: 10px;
}
.new-task__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
