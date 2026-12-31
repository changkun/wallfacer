<script setup lang="ts">
// The tasks that the answer below is about, which nobody has asked for: they have stopped or landed.
import { RouterLink } from 'vue-router';
import type { ChatNews, ChatNewsState } from '../api/types';
import { TASK_STATUS } from '../lib/labels';
import { taskLink } from '../lib/links';
import StateGlyph from '../ui/StateGlyph.vue';

defineProps<{ news: ChatNews[] }>();

/** How the task stood then. It may have gone on since. */
const STATE: Record<ChatNewsState, typeof TASK_STATUS.done> = { waits: TASK_STATUS.waiting, failed: TASK_STATUS.failed, landed: TASK_STATUS.done };
</script>

<template>
  <ul class="news" aria-label="Task updates">
    <li v-for="n in news" :key="n.task">
      <RouterLink class="news__task" :to="taskLink(n.task)"><StateGlyph :glyph="STATE[n.state].glyph" :label="STATE[n.state].label" :size="13" /> <span>{{ n.title }}</span></RouterLink>
    </li>
  </ul>
</template>

<style scoped>
.news {
  display: flex;
  flex-direction: column;
  margin: 0 0 -12px; /* it belongs to the answer below */
  padding: 0;
  list-style: none;
}
.news__task {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: max(24px, var(--touch));
  font-size: var(--fs-sm);
  line-height: 1.35;
  color: var(--ink-3);
  text-decoration: none;
}
.news__task:hover {
  color: var(--ink);
}
.news__task > svg {
  flex: none;
}
.news__task > span {
  overflow-wrap: anywhere;
}
</style>
