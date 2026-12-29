<script setup lang="ts">
// What there is to a stop on the way to the branch below its line: the words of git or of a
// command, and the files that Wallfacer can commit.
import type { TaskRecord } from '../../api/types';
import type { LandingStop } from '../../api/types.gen';
import CommitChanges from './CommitChanges.vue';

defineProps<{ task: TaskRecord; stop: LandingStop }>();
</script>

<template>
  <div>
    <details v-if="stop.detail" class="stop__output">
      <summary>Output</summary>
      <pre tabindex="0">{{ stop.detail }}</pre>
    </details>
    <CommitChanges v-if="stop.uncommitted" :task="task" :uncommitted="stop.uncommitted" />
  </div>
</template>

<style scoped>
.stop__output summary {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: max(24px, var(--touch));
  cursor: pointer;
}
.stop__output pre {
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
