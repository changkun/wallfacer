<script lang="ts">
import type { EventPlan } from '../api/types';
import { t } from '../i18n';

export type Steps = Pick<EventPlan, 'prepare' | 'notes' | 'write_up' | 'task'>;

/** In the order of time, and the one last that has a text, which is below it. A switch names what is done, and a line of options only what comes of it. */
export const STEPS = [
  { id: 'prepare', label: t('Brief'), does: t('Write brief'), note: t('Before', { as: 'event' }) },
  { id: 'notes', label: t('Note'), does: t('Create note'), note: t('At start') },
  { id: 'write_up', label: t('Summary'), does: t('Write summary'), note: t('After', { as: 'event' }) },
  { id: 'task', label: t('Task'), does: t('Start task'), note: t('At start') },
] as const satisfies { id: keyof Steps; label: string; does: string; note: string }[];
</script>

<script setup lang="ts">
// What agents do before, during and after an event: a switch for each, and at the end the text for
// the one that works at it. What else is set stands before that, in the slot. Whoever mounts it
// saves a change and passes back what is stored.
import { computed, nextTick, ref } from 'vue';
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
const others = STEPS.filter((s) => s.id !== 'task');
const task = STEPS.find((s) => s.id === 'task')!;

/** What is written for the task here. It stays when it cannot be saved. */
const draft = ref<string>();
const field = ref<InstanceType<typeof MarkdownField> | null>(null);

async function setTask(on: boolean) {
  if (props.inForm) return emit('change', { task: on ? '' : undefined });
  draft.value = on ? '' : undefined;
  if (!on && props.steps.task) emit('change', { task: undefined });
  await nextTick();
  // A card that is as high as the window scrolls.
  field.value?.element().closest('.md-field')?.scrollIntoView?.({ block: 'nearest' });
}
const text = computed(() => draft.value ?? props.steps.task);
</script>

<template>
  <div class="plan-steps">
    <AppSwitch v-for="s in others" :key="s.id" :on="!!steps[s.id]" :busy="busy" :label="s.does" :note="s.note" @change="emit('change', { [s.id]: $event || undefined })" />
    <slot />
    <template v-if="!withoutTask">
      <AppSwitch :on="text !== undefined" :busy="busy" :label="task.does" :note="task.note" @change="setTask" />
      <MarkdownField v-if="!inForm && text !== undefined" ref="field" class="plan-steps__text" :model-value="text" :rows="3" kind="task" label="Task" placeholder="Describe the task" :sources="[fileSource, taskTexts]" @update:model-value="draft = $event">
        <button v-if="draft !== undefined && draft !== steps.task" type="button" class="btn quiet lead" :disabled="busy || !draft.trim()" @click="emit('change', { task: draft })">Save</button>
      </MarkdownField>
    </template>
  </div>
</template>

<style scoped>
.plan-steps {
  display: flex;
  flex-direction: column;
}
.plan-steps > .app-switch {
  min-height: var(--h-control);
}
.plan-steps__text {
  margin-top: 6px;
}
</style>
