<script setup lang="ts">
// What was asked: the text, the files that came with it, and what it was before.
import { computed, ref } from 'vue';
import type { TaskRecord } from '../../api/types';
import { filesHere } from '../../team/here';
import AppIcon from '../../ui/AppIcon.vue';
import CopyButton from '../../ui/CopyButton.vue';
import FileList from '../../ui/FileList.vue';
import MarkdownText from '../../ui/MarkdownText.vue';

const props = defineProps<{ task: TaskRecord }>();
const raw = ref(false);
const earlier = computed(() => [...props.task.prompt_history ?? []].reverse());
</script>

<template>
  <div class="prompt">
    <pre v-if="raw" class="prompt__raw">{{ task.prompt }}</pre>
    <MarkdownText v-else :text="task.prompt" />
    <FileList label="Attachments" :files="filesHere(task)" />
    <p class="prompt__tools">
      <CopyButton :text="task.prompt" label="Copy prompt" />
      <button type="button" class="btn quiet" :aria-pressed="raw" @click="raw = !raw">{{ raw ? 'Formatted' : 'Raw' }}</button>
    </p>
    <details v-if="earlier.length" class="prompt__earlier">
      <summary><AppIcon name="chevron-right" :size="11" /> {{ earlier.length }} earlier</summary>
      <MarkdownText v-for="(p, i) in earlier" :key="earlier.length - i" :text="p" />
    </details>
  </div>
</template>

<style scoped>
.prompt {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.prompt__raw {
  margin: 0;
  font: 12px / 1.55 var(--font-mono);
  letter-spacing: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
/* The icon of the first one stands on the edge of the text. */
.prompt__tools {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0 0 0 -6px;
}
.prompt__earlier > summary {
  display: flex;
  align-items: center;
  gap: 6px;
  width: fit-content;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  list-style: none;
  cursor: pointer;
}
.prompt__earlier > summary::-webkit-details-marker {
  display: none;
}
.prompt__earlier > summary:hover {
  color: var(--ink);
}
.prompt__earlier[open] > summary > svg {
  rotate: 90deg;
}
.prompt__earlier > :not(summary) {
  padding: 12px 0 12px 17px;
}
.prompt__earlier > :not(summary) + :not(summary) {
  border-top: 1px solid var(--rule);
}
</style>
