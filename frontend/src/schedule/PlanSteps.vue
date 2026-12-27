<script setup lang="ts">
// What Wallfacer does at an event: a switch for each thing, and the text of the task that
// starts. Whoever mounts it saves a change and passes back what is stored. In a form that
// is saved as a whole, the text is part of it from the first letter.
import { computed, ref } from 'vue';
import type { EventPlan } from '../api/types';
import { fileSource } from '../chat/mentions';
import { taskTexts } from '../task/readyTexts';
import AppSwitch from '../ui/AppSwitch.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';

export type Steps = Pick<EventPlan, 'prepare' | 'notes' | 'write_up' | 'task'>;

const props = defineProps<{ steps: Steps; busy?: boolean; inForm?: boolean }>();
const emit = defineEmits<{ change: [Steps] }>();

/** What is written for the task here. It stays when it cannot be saved. */
const draft = ref<string>();

function setTask(on: boolean) {
  if (props.inForm) return emit('change', { task: on ? '' : undefined });
  draft.value = on ? '' : undefined;
  if (!on && props.steps.task) emit('change', { task: undefined });
}
function write(text: string) {
  if (props.inForm) emit('change', { task: text });
  else draft.value = text;
}
const text = computed(() => draft.value ?? props.steps.task);
</script>

<template>
  <div class="plan-steps">
    <AppSwitch :on="!!steps.prepare" :busy="busy" label="Write a brief before it" @change="emit('change', { prepare: $event || undefined })" />
    <AppSwitch :on="!!steps.notes" :busy="busy" label="Open a note when it begins" @change="emit('change', { notes: $event || undefined })" />
    <AppSwitch :on="!!steps.write_up" :busy="busy" label="Write the note up afterwards" @change="emit('change', { write_up: $event || undefined })" />
    <AppSwitch :on="text !== undefined" :busy="busy" label="Start a task when it begins" @change="setTask" />
    <template v-if="text !== undefined">
      <MarkdownField class="plan-steps__task" :model-value="text" :rows="3" label="What the agent should do" placeholder="Describe the task" :sources="[fileSource, taskTexts]" @update:model-value="write" />
      <button v-if="draft !== undefined && draft !== steps.task" type="button" class="btn sm plan-steps__save" :disabled="busy || !draft.trim()" @click="emit('change', { task: draft })">Save the task</button>
    </template>
  </div>
</template>

<style scoped>
.plan-steps {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 8px 24px;
}
.plan-steps__task,
.plan-steps__save {
  grid-column: 1 / -1;
}
.plan-steps__save {
  justify-self: end;
}
</style>
