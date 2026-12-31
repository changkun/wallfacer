<script setup lang="ts">
// A group of settings under one heading: rows on the page, and a foot for what is done
// with all of them. A row of the class row-field is a word and a field, which stay
// beside each other. One of the class row-stacks has more beside its text than fits
// into a narrow page, and puts it below the text there.
defineProps<{ title: string; /** The title only repeats the name of the page, and is not drawn. */ bare?: boolean }>();
</script>

<template>
  <section class="group" :aria-label="title">
    <header v-if="!bare" class="group-head">
      <slot name="icon" />
      <h2>{{ title }}</h2>
      <slot name="state" />
    </header>
    <div class="rows settings-card__rows"><slot /></div>
    <footer v-if="$slots.foot" class="group-foot"><slot name="foot" /></footer>
  </section>
</template>

<style scoped>
.settings-card__rows {
  container-type: inline-size;
}
/* Its steps have longer words than those of a list. */
.settings-card__rows {
  --step: calc(var(--w-step) * 1.2);
}
.settings-card__rows :deep(:is(.row-stacks, .row-field) > .field) {
  width: 340px;
}
/* Beside a field, the text would have less than half of the row. */
@container (max-width: 560px) {
  .settings-card__rows :deep(.row-stacks) {
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
    padding-bottom: 8px;
  }
  .settings-card__rows :deep(.row-stacks > .row-main) {
    padding-bottom: 0;
  }
  /* Below the text, words begin on its left edge. */
  .settings-card__rows :deep(.row-stacks > .row-end > .btn.quiet:not(.lead):first-child) {
    margin-left: calc(-1 * var(--beside));
  }
  .settings-card__rows :deep(.row-stacks > .words-only.words-only) {
    margin-inline: -9px -6px;
  }
  .settings-card__rows :deep(.row-field > .field) {
    flex: none;
    width: 66%;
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
