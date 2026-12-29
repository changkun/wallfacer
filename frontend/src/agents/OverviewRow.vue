<script setup lang="ts">
// An agent, a workflow or what one can begin with, in a list of them: its mark, its name, what
// is said of it, and how its last run ended. A press anywhere opens it.
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import LastRun from './LastRun.vue';
import type { Run } from './usage';

defineProps<{ /** Without an address, a press is told to the list. */ to?: RouteLocationRaw; name: string; run?: Run; title?: string; disabled?: boolean }>();
const emit = defineEmits<{ open: [] }>();
</script>

<template>
  <li class="row clickable overview-row" :title="title">
    <slot name="mark" />
    <span class="overview-row__words">
      <RouterLink v-if="to" class="overview-row__name" :to="to">{{ name }}</RouterLink>
      <button v-else type="button" class="overview-row__name" :disabled="disabled" @click="emit('open')">{{ name }}</button>
      <span v-if="$slots.default" class="overview-row__about"><slot /></span>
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
  font-size: var(--fs-base);
  text-align: left;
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
