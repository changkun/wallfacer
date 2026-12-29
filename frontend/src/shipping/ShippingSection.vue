<script setup lang="ts">
// A part of the page Shipping: its name, a word about it, and rows.
defineProps<{ title: string; about?: string; /** It is the only part, and its name is only spoken. */ bare?: boolean }>();
</script>

<template>
  <section class="ship-section" :aria-label="title">
    <header v-if="!bare" class="ship-section__head">
      <h2>{{ title }}</h2>
      <span>{{ about }}</span>
    </header>
    <ul class="ship-section__rows"><slot /></ul>
  </section>
</template>

<style scoped>
.ship-section + .ship-section {
  margin-top: 22px;
}
.ship-section__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.ship-section__head h2 {
  margin: 0;
  font-size: inherit;
  font-weight: var(--fw-medium);
}
.ship-section__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
