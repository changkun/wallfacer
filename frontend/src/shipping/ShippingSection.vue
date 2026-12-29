<script setup lang="ts">
// A group of the page Shipping: its name, what belongs to all of its rows, and the rows, or a
// list that has its own.
import ListHead from '../ui/ListHead.vue';

defineProps<{
  title: string;
  /** What it is called where its title is an amount, for those who do not see the page. */
  label?: string;
  about?: string;
  /** The tooltip of its title. */
  hint?: string;
}>();
</script>

<template>
  <section class="ship-section" :aria-label="label ?? title">
    <header class="ship-section__head">
      <div :title="hint"><ListHead :name="title" :note="about" /></div>
      <slot name="beside" />
      <div v-if="$slots.tool" class="ship-section__tool"><slot name="tool" /></div>
    </header>
    <slot name="list" />
    <ul v-if="$slots.default" class="ship-section__rows"><slot /></ul>
  </section>
</template>

<style scoped>
.ship-section__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--h-control);
  margin-bottom: 2px;
}
.ship-section__tool {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}
.ship-section__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
