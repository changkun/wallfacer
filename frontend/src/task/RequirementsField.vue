<script setup lang="ts">
// What has to be true once the task is done, one per line. Its row stays while the window is open: one
// that left with the focus would move the button that was pressed.
import { nextTick, onMounted, ref } from 'vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import type { Source } from '../ui/markdown/useSuggestions';

const text = defineModel<string>({ required: true });
/** It was asked for, or somebody is in it. */
const open = defineModel<boolean>('open', { default: false });
defineProps<{ sources?: Source[] }>();

const field = ref<InstanceType<typeof MarkdownField> | null>(null);
onMounted(async () => {
  if (!open.value) return;
  await nextTick(); // the menu that has added it gives the focus back first
  field.value?.focus();
});
</script>

<template>
  <div class="option option--lines" @click.self="field?.focus()">
    <span class="option__name" aria-hidden="true">Requirements</span>
    <MarkdownField ref="field" v-model="text" class="option__value" plain :rows="1" label="Requirements" placeholder="One per line" :sources="sources" @focusin="open = true" />
  </div>
</template>
