<script setup lang="ts">
// Something that is broken for everybody, over the page: what, why, and what can be done.
defineProps<{ title: string; /** Its name for those who do not see it, without what changes. */ label: string }>();
</script>

<template>
  <section class="red-notice" :aria-label="label">
    <div class="red-notice__text">
      <h3 class="red-notice__title">{{ title }}</h3>
      <slot />
    </div>
    <div class="red-notice__actions"><slot name="actions" /></div>
    <div v-if="$slots.below" class="red-notice__below"><slot name="below" /></div>
  </section>
</template>

<style scoped>
.red-notice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  margin-bottom: 14px;
  padding: 11px 12px 11px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
}
.red-notice__text {
  flex: 1 1 260px;
  min-width: 0;
}
.red-notice__title {
  margin: 0;
  color: var(--err-ink);
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
}
.red-notice__text :deep(p) {
  margin: 3px 0 0;
  color: var(--ink-2);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.red-notice__text :deep(a) {
  color: var(--ink);
}
.red-notice__actions {
  display: flex;
  gap: 6px;
}
/* Below the text, its first quiet button begins where the text does. */
@media (max-width: 600px) {
  .red-notice__actions {
    margin-left: -8px;
  }
}
.red-notice__below {
  flex: 1 1 100%;
  min-width: 0;
}
</style>
