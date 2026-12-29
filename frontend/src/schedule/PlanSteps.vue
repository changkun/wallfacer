<script lang="ts">
import type { EventPlan } from '../api/types';

export type Steps = Pick<EventPlan, 'prepare' | 'notes' | 'write_up' | 'task'>;

/** In the order of time. The first word names it in a line of options as well. */
export const STEPS = [
  { id: 'prepare', label: 'Brief', note: 'Before' },
  { id: 'notes', label: 'Note', note: 'At start' },
  { id: 'task', label: 'Agent', note: 'At start' },
  { id: 'write_up', label: 'Summary', note: 'After' },
] as const satisfies { id: keyof Steps; label: string; note: string }[];
</script>

<script setup lang="ts">
// What agents do before, during and after an event: a switch for each, and the text for the
// one that works at it. Whoever mounts it saves a change and passes back what is stored.
import { computed, ref } from 'vue';
import { fileSource } from '../chat/mentions';
import { taskTexts } from '../task/readyTexts';
import AppSwitch from '../ui/AppSwitch.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';

const props = defineProps<{
  steps: Steps;
  busy?: boolean;
  /** The form is saved as a whole, and has the text itself. */
  inForm?: boolean;
  withoutTask?: boolean;
}>();
const emit = defineEmits<{ change: [Steps] }>();

/** What is written for the task here. It stays when it cannot be saved. */
const draft = ref<string>();

function setTask(on: boolean) {
  if (props.inForm) return emit('change', { task: on ? '' : undefined });
  draft.value = on ? '' : undefined;
  if (!on && props.steps.task) emit('change', { task: undefined });
}
const text = computed(() => draft.value ?? props.steps.task);
</script>

<template>
  <div class="plan-steps">
    <template v-for="s in STEPS" :key="s.id">
      <AppSwitch v-if="s.id !== 'task'" :on="!!steps[s.id]" :busy="busy" :label="s.label" :note="s.note" @change="emit('change', { [s.id]: $event || undefined })" />
      <template v-else-if="!withoutTask">
        <AppSwitch :on="text !== undefined" :busy="busy" :label="s.label" :note="s.note" @change="setTask" />
        <template v-if="!inForm && text !== undefined">
          <MarkdownField :model-value="text" :rows="3" label="Prompt" placeholder="Describe the task" :sources="[fileSource, taskTexts]" @update:model-value="draft = $event" />
          <button v-if="draft !== undefined && draft !== steps.task" type="button" class="btn quiet lead plan-steps__save" :disabled="busy || !draft.trim()" @click="emit('change', { task: draft })">Save</button>
        </template>
      </template>
    </template>
  </div>
</template>

<style scoped>
.plan-steps {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.plan-steps__save {
  align-self: end;
}
/* A switch is 40px high there. */
@media (max-width: 860px) {
  .plan-steps {
    gap: 0;
  }
  .plan-steps__save {
    margin-block: 8px;
  }
}
</style>
