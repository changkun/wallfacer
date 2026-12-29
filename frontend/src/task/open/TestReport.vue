<script setup lang="ts">
// What the agent of a test has written, and what those of earlier tests have.
import { computed } from 'vue';
import { ago, dateTime } from '../../lib/format';
import { useNow } from '../../lib/useNow';
import AppIcon from '../../ui/AppIcon.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import type { Answer } from './events';

const props = defineProps<{ /** The latest first. */ answers: Answer[] }>();
const now = useNow();
const earlier = computed(() => props.answers.slice(1));
</script>

<template>
  <MarkdownText :text="answers[0].text" />
  <details v-for="a in earlier" :key="a.id" class="report">
    <summary><AppIcon name="chevron-right" :size="11" /> Earlier test <time :title="dateTime(a.at, now)">{{ ago(a.at, now) }}</time></summary>
    <MarkdownText :text="a.text" />
  </details>
</template>

<style scoped>
.report {
  margin-top: 10px;
}
.report > summary {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--ink-3);
  list-style: none;
  cursor: pointer;
}
.report > summary::-webkit-details-marker {
  display: none;
}
.report > summary:hover {
  color: var(--ink);
}
.report[open] > summary > svg {
  rotate: 90deg;
}
</style>
