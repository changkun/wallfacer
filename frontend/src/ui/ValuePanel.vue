<script setup lang="ts">
// Shows a value, and opens a panel with the fields that set it: a row of a sheet, or words
// among the buttons of a bar.
import { computed, ref } from 'vue';
import AppPanel from './AppPanel.vue';
import SelectButton from './SelectButton.vue';

const open = defineModel<boolean>('open', { default: false });
defineProps<{
  label: string;
  /** The value in words, or '' for none. */
  text: string;
  /** Among the buttons of a bar, which has no room for its name. */
  words?: boolean;
  title?: string;
  disabled?: boolean;
}>();

const trigger = ref<InstanceType<typeof SelectButton> | null>(null);
const anchor = computed(() => trigger.value?.anchor ?? null);
</script>

<template>
  <SelectButton
    ref="trigger" :small="words" :row="words ? undefined : label" opens="dialog" :text="text" placeholder="None" :open="open" :disabled="disabled"
    :aria-label="text ? `${label}: ${text}` : label" :title="title ?? (words ? label : undefined)" @click="open = !open"
  />
  <AppPanel v-model:open="open" :anchor="anchor" :label="label"><slot /></AppPanel>
</template>
