<script setup lang="ts">
// The name of the one thing that a page shows, as its heading in the bar.
defineProps<{ name: string; hint?: string }>();
</script>

<template><h1 class="bar-heading" :title="hint ?? name">{{ name }}</h1></template>

<style scoped>
.bar-heading {
  min-width: 0;
  margin: 0;
  overflow: hidden;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: 1.4;
  color: var(--ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}
@media (max-width: 860px) {
  .bar-heading {
    font-size: var(--fs-lg);
    font-weight: var(--fw-strong);
  }
}
</style>
