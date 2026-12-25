<script setup lang="ts">
// A group of settings under one heading: rows, and a foot for what is done
// with all of them.
defineProps<{ title: string }>();
</script>

<template>
  <section class="card" :aria-label="title">
    <header class="card-head">
      <slot name="icon" />
      <h2 class="settings-card__title">{{ title }}</h2>
      <slot name="state" />
    </header>
    <div class="rows settings-card__rows"><slot /></div>
    <footer v-if="$slots.foot" class="card-foot"><slot name="foot" /></footer>
  </section>
</template>

<style scoped>
.settings-card__title {
  flex: 1;
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.settings-card__rows :deep(.row-title) {
  white-space: normal;
}
.settings-card__rows :deep(.row-help) {
  line-height: 1.45;
}
</style>
