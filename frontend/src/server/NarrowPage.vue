<script setup lang="ts">
// A page with one question: what it is about, and what to do.
import { usePageHeading } from '../ui/bar';

defineProps<{ title: string }>();
usePageHeading(() => true);
</script>

<template>
  <main class="narrow">
    <slot name="top" />
    <h1>{{ title }}</h1>
    <slot />
  </main>
</template>

<style scoped>
.narrow {
  display: flex;
  flex-direction: column;
  gap: 14px;
  width: min(360px, 100%);
  box-sizing: border-box;
  margin: 0 auto;
  padding: clamp(32px, 16vh, 160px) 20px 40px;
}
h1 {
  margin: 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
}
.narrow :deep(p) {
  margin: 0;
  line-height: 1.5;
  color: var(--ink-2);
}
</style>
