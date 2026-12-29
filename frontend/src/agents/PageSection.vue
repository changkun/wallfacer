<script setup lang="ts">
// A part of the page of the agents: its title, with what can be added to it at the right.
import type { RouteLocationRaw } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';

defineProps<{ title: string; add?: { label: string; to: RouteLocationRaw } }>();
</script>

<template>
  <section class="page-section" :aria-label="title">
    <header class="page-section__head">
      <h2>{{ title }}</h2>
      <RouterLink v-if="add" class="btn quiet at-end" :to="add.to" :aria-label="add.label"><AppIcon name="add" :size="14" /> New</RouterLink>
    </header>
    <slot />
  </section>
</template>

<style scoped>
.page-section + .page-section {
  margin-top: 32px;
}
.page-section__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 28px;
  margin-bottom: 8px;
}
.page-section__head > h2 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
</style>
