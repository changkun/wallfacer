<script setup lang="ts">
// Changes the text of a task on the board of a team. Mounted for one task at a time. When
// somebody else has changed it meanwhile, their text is shown before it is replaced.
import { computed, ref } from 'vue';
import type { BoardTaskDetail, BoardText } from '../api/types';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownText from '../ui/MarkdownText.vue';
import { hint } from '../ui/shortcuts';
import { titleOf, type TeamBoard } from './board';
import { problemOf } from './form';
import TeamTaskFields from './TeamTaskFields.vue';

const props = defineProps<{
  board: TeamBoard;
  /** The task as the server has it now. */
  task: BoardTaskDetail;
}>();
const emit = defineEmits<{ close: [] }>();
const dialog = useDialogStore();

const copyOf = ({ title, text, criteria, tags, needs }: BoardText): BoardText => ({ title, text, criteria, tags: [...tags], needs: [...needs] });
const { version } = props.task;
const before = JSON.stringify(copyOf(props.task.wrote));
const form = ref(copyOf(props.task.wrote));
const changed = computed(() => JSON.stringify(form.value) !== before);
const problem = computed(() => problemOf(form.value));
const overtaken = computed(() => props.task.version !== version && props.task.changed_by !== props.board.view.you);

const saving = useAction(
  () => props.board.ask('PATCH', `/tasks/${props.task.id}`, { ...form.value, version: props.task.version }),
  { failed: 'The task was not changed.', inline: true },
);
async function save() {
  if (problem.value) return;
  if (!changed.value || await saving.run()) emit('close');
}
const mayLeave = () => !changed.value || dialog.confirm({
  title: 'Leave without saving?', message: 'The changes to this task are lost.', confirmLabel: 'Leave', cancelLabel: 'Go on writing', danger: true,
});
async function cancel() {
  if (await mayLeave()) emit('close');
}
const fields = ref<InstanceType<typeof TeamTaskFields> | null>(null);
</script>

<template>
  <AppDialog open title="Edit the task" size="wide" :before-close="mayLeave" :initial-focus="() => fields?.element()" @close="emit('close')">
    <div v-if="overtaken" class="edit-team-task__theirs" role="status">
      <strong>{{ titleOf(board.view, task.changed_by) }} has changed this task in the meantime.</strong> Take over what you need: yours replaces it.
      <MarkdownText class="edit-team-task__text" :text="task.wrote.text" />
    </div>
    <TeamTaskFields ref="fields" v-model="form" :board="board" :task-id="task.id" @submit="save" />
    <template #foot>
      <p v-if="saving.error.value" class="edit-team-task__error" role="alert">{{ saving.error.value }}</p>
      <button type="button" class="btn ghost" @click="cancel">Cancel</button>
      <button type="button" class="btn" :disabled="!!problem || !changed || saving.busy()" :title="problem || hint('submit')" @click="save">
        {{ saving.busy() ? 'Saving…' : overtaken ? 'Replace theirs' : 'Save' }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.edit-team-task__theirs {
  margin-bottom: 14px;
  padding: 10px 14px;
  border-radius: var(--r-lg);
  background: var(--bg-sunk);
}
.edit-team-task__text {
  max-height: 200px;
  margin-top: 6px;
  overflow-y: auto;
}
.edit-team-task__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
