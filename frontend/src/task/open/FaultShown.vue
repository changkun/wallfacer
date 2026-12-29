<script setup lang="ts">
// A problem of a review in full: what should be, how to see it, and what was said about it.
import MarkdownText from '../../ui/MarkdownText.vue';
import type { Fault } from './faults';
import ReviewTalk from './ReviewTalk.vue';

defineProps<{ fault: Fault }>();
</script>

<template>
  <MarkdownText v-if="fault.expected" :text="fault.expected" />
  <pre v-if="fault.how">{{ fault.how }}</pre>
  <ReviewTalk :said="fault.talk" />
</template>

<style scoped>
pre {
  max-height: 260px;
  margin: 8px 0;
  padding: 8px 12px;
  overflow: auto;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  font: 12px / 1.55 var(--font-mono);
  letter-spacing: 0;
  color: var(--ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
