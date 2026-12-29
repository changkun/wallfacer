<script setup lang="ts">
// Why accepted work is not on its branch, before what can be done about it.
import { computed } from 'vue';
import type { TaskRecord } from '../../api/types';
import { heldFolders } from '../../landing/line';
import LineQuestion from '../../landing/LineQuestion.vue';
import CommitChanges from './CommitChanges.vue';
import MarkdownText from '../../ui/MarkdownText.vue';

const props = defineProps<{ task: TaskRecord }>();

const stop = computed(() => (props.task.status === 'waiting' ? props.task.landing?.stop : undefined));
const held = computed(() => heldFolders(props.task));
</script>

<template>
  <section v-if="stop || held.length" class="landing" aria-label="Merge problem">
    <template v-if="stop">
      <MarkdownText :text="stop.text" />
      <details v-if="stop.detail">
        <summary>Output</summary>
        <pre tabindex="0">{{ stop.detail }}</pre>
      </details>
      <CommitChanges v-if="stop.uncommitted" :task="task" :uncommitted="stop.uncommitted" />
    </template>
    <LineQuestion v-for="folder in held" :key="folder" :folder="folder" />
  </section>
</template>

<style scoped>
.landing {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-bottom: 12px;
}
.landing summary {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: max(24px, var(--touch));
  cursor: pointer;
}
.landing pre {
  max-height: 200px;
  margin: 6px 0 0;
  padding: 8px 10px;
  overflow: auto;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  font: var(--fs-10) / 1.55 var(--font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
