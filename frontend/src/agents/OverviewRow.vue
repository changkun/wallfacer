<script setup lang="ts">
// An agent or a workflow in the list of them: its mark, its name, what is said of it, and how
// its last run ended. A press anywhere opens it.
import type { RouteLocationRaw } from 'vue-router';
import LastRun from './LastRun.vue';
import type { Run } from './usage';

defineProps<{ to: RouteLocationRaw; name: string; run?: Run; title?: string }>();
</script>

<template>
  <li class="row clickable overview-row" :title="title">
    <slot name="mark" />
    <span class="overview-row__words">
      <RouterLink class="overview-row__name" :to="to">{{ name }}</RouterLink>
      <span class="overview-row__about"><slot /></span>
    </span>
    <LastRun v-if="run" class="row-end" :run="run" />
  </li>
</template>

<style scoped>
.overview-row {
  position: relative;
  gap: 12px;
}
.overview-row__words {
  display: flex;
  flex: 1;
  align-items: baseline;
  gap: 2px 12px;
  min-width: 0;
}
.overview-row__name,
.overview-row__about {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.overview-row__name {
  flex: 0 0 190px;
  color: inherit;
  text-decoration: none;
}
/* The link covers the row, so it is pressed anywhere. */
.overview-row__name::after {
  content: '';
  position: absolute;
  inset: 0;
}
.overview-row__name:focus-visible {
  outline: none;
}
.overview-row:has(.overview-row__name:focus-visible) {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.overview-row__about {
  flex: 1;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
@media (max-width: 720px) {
  .overview-row__words {
    flex-direction: column;
    align-items: stretch;
    line-height: 1.35;
  }
  .overview-row__name {
    flex: none;
  }
}
</style>
