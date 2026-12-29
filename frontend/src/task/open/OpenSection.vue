<script setup lang="ts">
// A part of the open task: a heading, what can be done with it, and its content.
defineProps<{ title: string; note?: string }>();
</script>

<template>
  <section class="open-section">
    <header>
      <h3>{{ title }}</h3>
      <span v-if="note" class="open-section__note">{{ note }}</span>
      <div class="open-section__tools"><slot name="tools" /></div>
    </header>
    <slot />
  </section>
</template>

<style scoped>
.open-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}
.open-section > header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 10px;
  min-height: 26px;
}
h3 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  color: var(--ink);
}
.open-section__note {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.open-section__tools {
  align-items: center;
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-left: auto;
}
/* An icon that ends the line stands on the edge of the text below, not the edge of its button. */
.open-section__tools > :deep(.icon-btn.sm:last-child) {
  margin-right: -6px;
}
@media (max-width: 860px) {
  .open-section__tools > :deep(.icon-btn.sm:last-child) {
    margin-right: -11px;
  }
}
</style>
