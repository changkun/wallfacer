<script setup lang="ts">
// What has to be true once the task is done, one per line. An empty one can be put away.
import { nextTick, onMounted, ref } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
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
  <MarkdownField ref="field" v-model="text" class="requirements" small :rows="1" label="Requirements" placeholder="Requirements, one per line" :sources="sources" @focusin="open = true">
    <button v-if="!text" type="button" class="icon-btn sm requirements__away" aria-label="Remove requirements" title="Remove requirements" @click="open = false"><AppIcon name="close" :size="12" /></button>
  </MarkdownField>
</template>

<style scoped>
.requirements__away {
  margin-left: auto;
}
</style>
