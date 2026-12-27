<script setup lang="ts">
// A group of settings under one heading: rows, and a foot for what is done
// with all of them. A row of the class row-stacks has more beside its text than
// fits on a phone, such as a field, and puts it below the text there.
defineProps<{ title: string; /** The title only repeats the name of the tab, and is not drawn. */ bare?: boolean }>();
</script>

<template>
  <section class="card" :aria-label="title">
    <header v-if="!bare" class="card-head">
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
.settings-card__rows :deep(.row-stacks > .field) {
  width: 340px;
}
@media (max-width: 720px) {
  .settings-card__rows :deep(.row-stacks) {
    flex-direction: column;
    align-items: stretch;
    gap: 6px;
  }
  .settings-card__rows :deep(.row-stacks > .field) {
    width: 100%;
    margin: 0;
  }
  .settings-card__rows :deep(.row-stacks > .row-end) {
    margin: 0;
  }
}
</style>
