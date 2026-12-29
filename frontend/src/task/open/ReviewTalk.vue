<script setup lang="ts">
// What the reviewer and the agent said to each other.
import { time } from '../../lib/format';
import MarkdownText from '../../ui/MarkdownText.vue';
import type { Said } from './faults';

defineProps<{ said: Said[] }>();
</script>

<template>
  <ol class="talk">
    <li v-for="(s, i) in said" :key="i">
      <span class="talk__who" :title="`Round ${s.round}, ${time(s.at)}`">{{ s.by === 'reviewer' ? 'Reviewer' : 'Agent' }}</span>
      <MarkdownText :text="s.text" />
    </li>
  </ol>
</template>

<style scoped>
.talk {
  margin: 0;
  padding: 0;
  list-style: none;
}
.talk > li {
  display: grid;
  grid-template-columns: 72px 1fr;
  gap: 8px;
  padding: 4px 0;
}
.talk__who {
  line-height: 1.6;
  color: var(--ink-3);
}
@media (max-width: 480px) {
  .talk > li {
    grid-template-columns: 1fr;
    gap: 0;
  }
}
</style>
