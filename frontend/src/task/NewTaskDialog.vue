<script setup lang="ts">
// Writes a new task. Closing keeps what was written for the next time.
import { computed, ref } from 'vue';
import AppDialog from '../ui/AppDialog.vue';
import { ME } from '../team/form';
import { useTeamStore } from '../team/team';
import TeamTaskFields from '../team/TeamTaskFields.vue';
import WhoField from '../team/WhoField.vue';
import BeginButton from './BeginButton.vue';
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
function clear() {
  task.clear();
  text()?.focus();
}
async function add() {
  if (!problem.value && await task.add()) emit('close');
}
</script>

<template>
  <AppDialog :open="open" :title="task.routine ? t('New routine') : t('New task')" size="wide" sheet paper :initial-focus="text" @close="emit('close')">
    <TaskForm v-if="task.who === ME" ref="fields" v-model="task.form" @submit="add">
      <template v-if="team.board" #who><WhoField v-model="task.who" :board="team.board" /></template>
      <template #error><p class="sheet-error" role="alert">{{ task.error }}</p></template>
      <template #send><BeginButton :starts="task.starts" :problem="problem" :busy="task.busy" @click="add" /></template>
    </TaskForm>
    <TeamTaskFields v-else-if="team.board" ref="forOthers" v-model="task.forOthers" :board="team.board" @submit="add">
      <template #who><WhoField v-model="task.who" :board="team.board" /></template>
      <template #error><p class="sheet-error" role="alert">{{ task.error }}</p></template>
      <template #send><BeginButton :starts="task.starts" :problem="problem" :busy="task.busy" @click="add" /></template>
    </TeamTaskFields>
    <template v-if="!task.untouched" #head-actions><button type="button" class="btn quiet" @click="clear">Clear</button></template>
  </AppDialog>
</template>
