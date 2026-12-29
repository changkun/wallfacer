<script setup lang="ts">
// What the agent of a task at work does now, and what it has said last.
import { computed, ref } from 'vue';
import type { TaskEvent, TaskRecord } from '../../api/types';
import { plainText } from '../../lib/plainText';
import WorkLine from '../../steps/WorkLine.vue';
import { nowOf } from './events';
import { useTranscript } from './transcript';

const props = defineProps<{ task: TaskRecord; events: TaskEvent[] }>();

const output = useTranscript(() => props.task, ref('steps'));
const now = computed(() => nowOf(props.task, props.events, output.now.value));
const folders = computed(() => Object.values(props.task.worktree_paths ?? {}));
/** While the agent begins once more, what it said before is not what it does now. */
const hasBegun = computed(() => now.value === output.now.value);
const said = computed(() => (hasBegun.value ? plainText(output.turns.value.at(-1)?.rows.findLast((r) => r.kind === 'text')?.summary) : ''));
</script>

<template>
  <section class="working" aria-label="Now">
    <WorkLine :now="now" :used="output.used.value" :folders="folders" />
    <p class="working__said">{{ said }}</p>
  </section>
</template>

<style scoped>
.working > :first-child {
  padding: 0;
}
/* It has the room of three lines from the beginning, so that nothing moves when it speaks. */
.working__said {
  display: -webkit-box;
  height: 4.8em;
  margin: 4px 0 0 22px;
  overflow: hidden;
  line-height: 1.6;
  color: var(--ink-2);
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
}
</style>
