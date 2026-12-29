<script setup lang="ts">
// Changes a task that is still in the backlog. Mounted for one task at a time;
// what the server brings meanwhile does not overwrite what is being written, and
// what is written does not overwrite a text that the person has not seen.
import { computed, nextTick, ref, shallowRef } from 'vue';
import { ApiError } from '../api/client';
import type { Task } from '../api/types';
import { PHONE, useMedia } from '../lib/useSize';
import { call } from '../stores/call';
import { useTaskStore } from '../stores/tasks';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import ChangedElsewhere from '../ui/ChangedElsewhere.vue';
import { useDialogStore } from '../ui/dialog';
import MarkdownText from '../ui/MarkdownText.vue';
import { bringIntoView } from '../ui/motion';
import SubmitButton from '../ui/SubmitButton.vue';
import { changesOf, formOf, problemOf, type TaskForm as Form } from './taskForm';
import TaskForm from './TaskForm.vue';

const props = defineProps<{ task: Task }>();
const emit = defineEmits<{ close: [] }>();

const tasks = useTaskStore();
const dialog = useDialogStore();
const phone = useMedia(PHONE);

type Text = Pick<Form, 'prompt' | 'criteria'>;
const before = ref(formOf(props.task));
const form = ref(formOf(props.task));
const changes = computed(() => changesOf(before.value, form.value));
const changed = computed(() => Object.keys(changes.value).length > 0);
const fields = ref<InstanceType<typeof TaskForm> | null>(null);
const problem = computed(() => problemOf(form.value) || fields.value?.problem || '');

/** What somebody else has made of the texts that this person writes, until one of both is chosen. */
const other = shallowRef<Partial<Text> | null>(null);
const choice = ref<InstanceType<typeof ChangedElsewhere> | null>(null);

/** Answers whether the task has the changes. */
async function send(): Promise<boolean> {
  const parts = (['prompt', 'criteria'] as const).filter((part) => part in changes.value);
  const was = parts.length ? { was: Object.fromEntries(parts.map((part) => [part, before.value[part]])) } : {};
  try {
    await tasks.send(props.task.id, call('PATCH /tasks/{id}', { id: props.task.id, body: { ...changes.value, ...was } }));
    return true;
  } catch (e) {
    if (!(e instanceof ApiError && e.code === 'task_text_changed')) throw e;
    const now = e.details as unknown as Text;
    other.value = Object.fromEntries(parts.filter((part) => now[part] !== before.value[part]).map((part) => [part, now[part]]));
    await nextTick();
    bringIntoView(choice.value?.$el, { block: 'nearest' }); // the form can be longer than the screen
    return false;
  }
}
const saving = useAction(async () => { if (await send()) emit('close'); }, { failed: 'The task was not saved.', inline: true });
const idle = computed(() => !changed.value || !!other.value || saving.busy());
function save() {
  if (problem.value || other.value) return;
  if (changed.value) void saving.run();
  else emit('close');
}
/** The other text has been read, and is what this person goes on from. */
function choose(theirs: boolean) {
  Object.assign(before.value, other.value);
  if (theirs) Object.assign(form.value, other.value);
  other.value = null;
  if (!theirs) save();
}
const mayLeave = () => !changed.value || dialog.discard('Your changes to this task are not saved.');
</script>

<template>
  <AppDialog open title="Edit task" size="wide" sheet :before-close="mayLeave" :initial-focus="() => fields?.prompt()" @close="emit('close')">
    <ChangedElsewhere v-if="other" ref="choice" of="task" class="edit-task__other" @mine="choose(false)" @other="choose(true)">
      <MarkdownText v-if="other.prompt !== undefined" :text="other.prompt" />
      <template v-if="other.criteria !== undefined">
        <h3>Requirements</h3>
        <MarkdownText :text="other.criteria || 'None'" />
      </template>
    </ChangedElsewhere>
    <TaskForm ref="fields" v-model="form" :task-id="task.id" at-foot @submit="save">
      <template #error><p class="edit-task__error" role="alert">{{ saving.error.value }}</p></template>
      <template #send><SubmitButton :problem="problem" :disabled="idle" @click="save">{{ saving.busy() ? 'Saving…' : 'Save' }}</SubmitButton></template>
    </TaskForm>
    <template v-if="!phone" #foot>
      <p v-if="saving.error.value" class="edit-task__error" role="alert">{{ saving.error.value }}</p>
      <SubmitButton :problem="problem" :disabled="idle" @click="save">{{ saving.busy() ? 'Saving…' : 'Save' }}</SubmitButton>
    </template>
  </AppDialog>
</template>

<style scoped>
.edit-task__other {
  margin-bottom: 14px;
}
h3 {
  margin: 12px 0 4px;
  font-size: var(--fs-base);
}
h3:first-child {
  margin-top: 0;
}
.edit-task__error {
  flex: 1;
  margin: 0;
  color: var(--err-ink);
}
</style>
