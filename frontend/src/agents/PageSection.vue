<script setup lang="ts">
// A part of the page of the agents: its title, with what can be added to it at the right.
import type { RouteLocationRaw } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';

defineProps<{ title: string; add?: { label: string; to: RouteLocationRaw } }>();
</script>

<template>
  <section class="group page-section" :aria-label="title">
    <header class="group-head">
      <h2>{{ title }}</h2>
      <RouterLink v-if="add" class="btn quiet" :to="add.to" :aria-label="add.label" :aria-current="undefined"><AppIcon name="add" :size="14" /> New</RouterLink>
    </header>
    <slot />
  </section>
</template>

<style scoped>
.page-section {
  --overview-name: 200px; /* the first column of its rows */
}
.page-section + .page-section {
  margin-top: 32px;
}
</style>
