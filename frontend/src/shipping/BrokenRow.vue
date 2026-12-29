<script setup lang="ts">
// Something that is broken for everybody, among what needs the person: what, why, and what
// can be done.
import StateGlyph from '../ui/StateGlyph.vue';

defineProps<{ title: string; /** Its name for those who do not see it, without what changes. */ label: string }>();
</script>

<template>
  <li>
    <section class="broken" :aria-label="label">
      <StateGlyph class="broken__glyph" glyph="failed" label="" />
      <div class="broken__text">
        <h3 class="broken__title">{{ title }}</h3>
        <slot />
      </div>
      <div class="broken__actions"><slot name="actions" /></div>
      <div v-if="$slots.below" class="broken__below"><slot name="below" /></div>
    </section>
  </li>
</template>

<style scoped>
.broken {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 0 10px;
  padding: 8px 0;
  font-size: var(--fs-base);
}
.broken__glyph {
  align-self: start;
  margin-top: 1px;
}
.broken__title {
  margin: 0;
  font-size: inherit;
  font-weight: var(--fw-medium);
}
.broken__text :deep(p) {
  margin: 1px 0 0;
  color: var(--ink-3);
  line-height: 1.5;
}
.broken__text :deep(a) {
  color: var(--ink-2);
}
.broken__actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
.broken__below {
  grid-column: 2 / -1;
  min-width: 0;
  padding-top: 6px;
}
@media (max-width: 600px) {
  .broken__actions {
    grid-column: 2;
    margin: 4px 0 0 -8px;
  }
}
</style>
