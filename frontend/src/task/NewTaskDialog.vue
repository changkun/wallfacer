<script setup lang="ts">
// Writes a new task. Closing keeps what was written for the next time.
import { computed, ref } from 'vue';
import { PHONE, useMedia } from '../lib/useSize';
import AppDialog from '../ui/AppDialog.vue';
import { ME } from '../team/form';
import { useTeamStore } from '../team/team';
import TeamTaskFields from '../team/TeamTaskFields.vue';
import WhoField from '../team/WhoField.vue';
import BeginButtons from './BeginButtons.vue';
import { useNewTaskStore } from './newTask';
import TaskForm from './TaskForm.vue';

defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const task = useNewTaskStore();
const team = useTeamStore();
const phone = useMedia(PHONE);
const fields = ref<InstanceType<typeof TaskForm> | null>(null);
const forOthers = ref<InstanceType<typeof TeamTaskFields> | null>(null);
const text = () => (forOthers.value ? forOthers.value.element() : fields.value?.prompt());

const problem = computed(() => task.problem || fields.value?.problem || forOthers.value?.problem || '');
function clear() {
  task.clear();
  text()?.focus();
}
async function add(start: boolean) {
  if (!problem.value && await task.add(start)) emit('close');
}
</script>

<template>
  <AppDialog :open="open" :title="task.routine ? 'New routine' : 'New task'" size="wide" sheet :initial-focus="text" @close="emit('close')">
    <TaskForm v-if="task.who === ME" ref="fields" v-model="task.form" at-foot @submit="add(false)">
      <template v-if="team.board" #who><WhoField v-model="task.who" :board="team.board" /></template>
      <template #error><p class="new-task__error" role="alert">{{ task.error }}</p></template>
      <template #send><BeginButtons :starts="task.starts" :routine="task.routine" :problem="problem" :busy="task.busy" @add="add" /></template>
    </TaskForm>
    <TeamTaskFields v-else-if="team.board" ref="forOthers" v-model="task.forOthers" :board="team.board" at-foot @submit="add(false)">
      <template #who><WhoField v-model="task.who" :board="team.board" /></template>
      <template #error><p class="new-task__error" role="alert">{{ task.error }}</p></template>
      <template #send><BeginButtons :starts="task.starts" :routine="task.routine" :problem="problem" :busy="task.busy" @add="add" /></template>
    </TeamTaskFields>
    <template v-if="phone" #head-actions><button v-if="!task.untouched" type="button" class="btn quiet" @click="clear">Clear</button></template>
    <template v-else #foot>
      <button v-if="!task.untouched" type="button" class="btn quiet at-edge" @click="clear">Clear</button>
      <p class="new-task__error" role="alert">{{ task.error }}</p>
      <BeginButtons :starts="task.starts" :routine="task.routine" :problem="problem" :busy="task.busy" @add="add" />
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
