<script setup lang="ts">
import { RouterLink, useRoute } from 'vue-router';
import { BOARD } from '../lib/links';

const route = useRoute();
</script>

<template>
  <main class="unknown-page">
    <h1>Page not found</h1>
    <p>Wallfacer has no page at {{ route.path }}.</p>
    <RouterLink :to="BOARD" class="btn">Go to the board</RouterLink>
  </main>
</template>

<style scoped>
.unknown-page {
  display: grid;
  justify-items: center;
  align-content: center;
  gap: 12px;
  height: 100%;
  padding: 24px;
  color: var(--ink-2);
}
h1 {
  margin: 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-strong);
  color: var(--ink);
}
p {
  margin: 0 0 8px;
}
</style>
