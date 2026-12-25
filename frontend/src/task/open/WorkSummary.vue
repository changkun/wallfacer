<script setup lang="ts">
// What the agents did in a few parts, as another agent has written it down.
import { computed } from 'vue';
import { api } from '../../api/client';
import type { Task, TaskOversight } from '../../api/types';
import { plural, time } from '../../lib/format';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import { keepFresh } from '../../ui/keepFresh';
import { useResource } from '../../ui/resource';
import OpenSection from './OpenSection.vue';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task; of: 'impl' | 'test' }>();

const summary = keepFresh(useResource(
  (signal) => api<TaskOversight>('GET', inWorkspace(`/tasks/${props.task.id}/oversight${props.of === 'test' ? '?phase=test' : ''}`), undefined, signal),
  { reloadOn: [() => props.task.updated_at] },
), (shown) => ['pending', 'generating'].includes(shown?.status ?? ''));

const parts = computed(() => summary.data.value?.phases ?? []);
const says = computed(() => {
  if (parts.value.length) return '';
  switch (summary.data.value?.status) {
    case 'generating': return 'The summary is being written.';
    case 'failed': return 'The summary could not be written. The steps below are complete.';
    default: return '';
  }
});
</script>

<template>
  <OpenSection v-if="parts.length || says" :title="of === 'test' ? 'Summary of the test' : 'Summary of the work'">
    <p v-if="says" class="summary__quiet">{{ says }}</p>
    <div v-else class="card">
      <details v-for="(part, i) in parts" :key="i" class="summary">
        <summary>
          <AppIcon name="chevron-right" :size="12" />
          <span>{{ part.title }}</span>
          <time v-if="time(part.timestamp)">{{ time(part.timestamp) }}</time>
        </summary>
        <div class="summary__body">
          <MarkdownText :text="part.summary" />
          <ul v-if="part.actions?.length"><li v-for="a in part.actions" :key="a">{{ a }}</li></ul>
          <details v-if="part.commands?.length" class="summary__commands">
            <summary>{{ plural(part.commands.length, 'command') }}</summary>
            <pre>{{ part.commands.join('\n') }}</pre>
          </details>
          <p v-if="part.tools_used?.length" class="summary__quiet">Tools: {{ part.tools_used.join(', ') }}</p>
        </div>
      </details>
    </div>
  </OpenSection>
</template>

<style scoped>
.summary + .summary {
  border-top: 1px solid var(--rule);
}
.summary > summary {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 9px 14px;
  font-weight: var(--fw-medium);
  list-style: none;
  cursor: pointer;
}
summary::-webkit-details-marker {
  display: none;
}
.summary > summary > span {
  flex: 1;
  min-width: 0;
}
.summary > summary > svg {
  color: var(--ink-4);
  transition: rotate var(--dur-hover);
}
.summary[open] > summary > svg {
  rotate: 90deg;
}
.summary time {
  font-size: var(--fs-10);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.summary__body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 0 14px 12px 34px;
  font-size: var(--fs-base);
}
.summary__body :deep(.prose-content) {
  font-size: var(--fs-base);
}
.summary__body ul {
  margin: 0;
  padding-left: 18px;
}
.summary__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.summary__commands > summary {
  font-size: var(--fs-sm);
  color: var(--ink-2);
  cursor: pointer;
}
.summary__commands > pre {
  margin: 6px 0 0;
  padding: 8px 12px;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  font: 11.5px / 1.55 var(--font-mono);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
