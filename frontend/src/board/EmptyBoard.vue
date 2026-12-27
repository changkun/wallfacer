<script setup lang="ts">
// The first thing in a workspace without a task: a field to write one in, and the board that
// the team has for the same repository.
import { computed, onMounted, ref } from 'vue';
import FilesField from '../attachments/FilesField.vue';
import { useUiStore } from '../stores/ui';
import { useNewTaskStore } from '../task/newTask';
import { taskTexts } from '../task/readyTexts';
import { fileSource } from '../chat/mentions';
import { hint } from '../ui/shortcuts';
import TeamOffer from '../team/TeamOffer.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';

const emit = defineEmits<{ dismiss: [] }>();
const ui = useUiStore();
const workspace = useOpenWorkspaceStore();
const task = useNewTaskStore();
const field = ref<InstanceType<typeof FilesField> | null>(null);
onMounted(() => field.value?.focus());
const problem = computed(() => task.problem || field.value?.problem || '');
function add() {
  if (!problem.value) void task.add();
}
</script>

<template>
  <div class="empty-board">
    <form class="empty-board__form" @submit.prevent="add" @keydown.meta.enter.prevent="add" @keydown.ctrl.enter.prevent="add">
      <h1 class="empty-board__title">What do you want to work on?</h1>
      <p class="empty-board__hint">Describe it. The task goes to the backlog, and an agent works on it once you press Start.</p>
      <FilesField ref="field" v-model="task.form.prompt" v-model:files="task.form.files" :rows="4" label="What the agent should do" :sources="[fileSource, taskTexts]" placeholder="Add a dark theme to the settings page…" />
      <TeamOffer v-if="!workspace.state?.workspace.team_board" />
      <p v-if="task.error" class="empty-board__error" role="alert">{{ task.error }}</p>
      <div class="empty-board__foot">
        <button type="button" class="btn ghost" @click="emit('dismiss')">Show the empty board</button>
        <button type="button" class="btn ghost" @click="ui.newTask = true">More options</button>
        <button type="submit" class="btn" :disabled="!!problem || task.busy" :title="problem || hint('submit')">{{ task.busy ? 'Adding…' : task.label }}</button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.empty-board {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--sp-5);
  overflow: auto;
}
.empty-board__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
  width: min(600px, 100%);
}
.empty-board__title {
  margin: 0;
  font-size: var(--fs-2xl);
  font-weight: var(--fw-strong);
}
.empty-board__hint,
.empty-board__error {
  margin: 0;
  color: var(--ink-3);
}
.empty-board__error {
  color: var(--err-ink);
}
.empty-board__foot {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}
.empty-board__foot > :first-child {
  margin-right: auto;
}
</style>
