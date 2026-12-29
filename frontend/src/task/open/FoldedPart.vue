<script setup lang="ts">
// A part of the open task that is one line until somebody wants it, like the lines of the checks.
import AppIcon from '../../ui/AppIcon.vue';

defineProps<{ title: string }>();
</script>

<template>
  <details class="folded part">
    <summary>{{ title }} <AppIcon class="part__opens" name="chevron-right" :size="12" /></summary>
    <div class="part__in"><slot /></div>
  </details>
</template>

<style scoped>
.part > summary {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: max(var(--h-control), var(--touch));
  margin-inline: -8px;
  padding: 0 8px;
  border-radius: var(--r-sm);
  list-style: none;
  cursor: pointer;
}
.part > summary::-webkit-details-marker {
  display: none;
}
.part > summary:hover {
  background: var(--bg-hover);
}
.part__opens {
  color: var(--ink-4);
}
.part[open] > summary > .part__opens {
  rotate: 90deg;
}
.part__in {
  padding: 4px 0 18px;
}
</style>
