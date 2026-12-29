<script setup lang="ts">
// One of several controls in a line under a text: it shows its value, and a press opens a
// panel with the fields that set it.
import { computed, ref, type ComponentPublicInstance } from 'vue';
import AppPanel from './AppPanel.vue';
import type { IconName } from './icons';
import SelectButton from './SelectButton.vue';

const open = defineModel<boolean>('open', { default: false });
defineProps<{
  label: string;
  icon: IconName;
  /** The value in words, or '' for none. */
  text: string;
  /** The value is the one that holds without a choice. */
  usual?: boolean;
  title?: string;
  disabled?: boolean;
}>();

const trigger = ref<ComponentPublicInstance | null>(null);
const button = computed(() => trigger.value?.$el as HTMLElement | undefined ?? null);
</script>

<template>
  <SelectButton
    ref="trigger" inline opens="dialog" :icon="icon" :text="text || label" :usual="usual || !text" :open="open" :disabled="disabled"
    :aria-label="text ? `${label}: ${text}` : label" :title="title ?? label" @click="open = !open"
  />
  <AppPanel v-model:open="open" :anchor="button" :label="label"><slot /></AppPanel>
</template>
