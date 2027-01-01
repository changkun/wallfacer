<script setup lang="ts">
// What there is to a stop on the way to the branch below its line: the words of git or of a
// command, and the files that Wallfacer can commit.
import { ref } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { HookRun, LandingStop } from '../../api/types.gen';
import AppIcon from '../../ui/AppIcon.vue';
import CommitChanges from './CommitChanges.vue';
import HookShown from './HookShown.vue';

defineProps<{ task: TaskRecord; stop: LandingStop; /** The hook that has stopped it, which has all of its output. */ by?: HookRun }>();
const opened = ref(false);
</script>

<template>
  <div>
    <details v-if="stop.detail" class="stop__output" @toggle="opened = true">
      <summary>Output <AppIcon name="chevron-right" :size="12" /></summary>
      <HookShown v-if="by && opened" :at="`/tasks/${task.id}/hooks`" :run="by" />
      <pre v-else-if="!by" tabindex="0">{{ stop.detail }}</pre>
    </details>
    <CommitChanges v-if="stop.uncommitted" :task="task" :uncommitted="stop.uncommitted" />
  </div>
</template>

<style scoped>
.stop__output > summary {
  display: flex;
  align-items: center;
  gap: 6px;
  width: fit-content;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  line-height: max(24px, var(--touch));
  list-style: none;
  cursor: pointer;
}
.stop__output > summary::-webkit-details-marker {
  display: none;
}
.stop__output > summary:hover {
  color: var(--ink);
}
.stop__output[open] > summary > svg {
  rotate: 90deg;
}
.stop__output pre {
  max-height: 200px;
  margin: 6px 0 0;
  padding: 8px 10px;
  overflow: auto;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  font: var(--fs-xs) / 1.55 var(--font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
