<script setup lang="ts">
// A page or a panel with nothing on it: one line and what to do first, which is the slot.
defineProps<{ line: string }>();
</script>

<template>
  <div class="empty-page">
    <p class="empty-page__line">{{ line }}</p>
    <div v-if="$slots.default" class="empty-page__do"><slot /></div>
  </div>
</template>

<style scoped>
.empty-page {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  padding: 48px 16px;
  text-align: center;
}
.empty-page__line {
  margin: 0;
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.empty-page__do {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
}
</style>
