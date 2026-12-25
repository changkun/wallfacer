<script setup lang="ts">
// A part of the shipping page: its name, a word about it, one control, and rows.
defineProps<{ title: string; about?: string }>();
</script>

<template>
  <section class="ship-section">
    <header class="ship-section__head">
      <h3 class="ship-section__title">{{ title }}</h3>
      <span class="ship-section__about">{{ about }}</span>
      <slot name="action" />
    </header>
    <ul class="ship-section__rows"><slot /></ul>
  </section>
</template>

<style scoped>
.ship-section {
  margin-top: 20px;
}
.ship-section__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--h-control-sm);
  margin-bottom: 2px;
  padding: 0 10px;
  font-size: var(--fs-sm);
}
.ship-section__title {
  margin: 0;
  color: var(--ink-3);
  font-size: inherit;
  font-weight: var(--fw-medium);
}
.ship-section__about {
  flex: 1;
  color: var(--ink-3);
}
.ship-section__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
