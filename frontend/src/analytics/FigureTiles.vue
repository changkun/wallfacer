<script setup lang="ts">
// The few numbers that matter most, in one row.
export interface Tile {
  name: string;
  value: string;
  /** More about it, for a tooltip. */
  exact?: string;
  /** In smaller grey letters behind the value. */
  note?: string;
  /** That of its part in the bars of a chart. */
  color?: string;
}
defineProps<{ tiles: Tile[] }>();
</script>

<template>
  <dl class="tiles">
    <div v-for="t in tiles" :key="t.name" class="tile" :title="t.exact">
      <dt :class="{ state: t.color }" :style="t.color && { '--tone': t.color }">{{ t.name }}</dt>
      <dd>{{ t.value }}<small v-if="t.note" class="tile-note">{{ t.note }}</small></dd>
    </div>
  </dl>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(110px, 1fr));
  gap: 16px 24px;
  margin: 0;
  font-size: var(--fs-base);
}
.tile dt {
  font-size: inherit;
  color: var(--ink-3);
}
.tile dd {
  margin: 2px 0 0;
  font-weight: var(--fw-medium);
  font-variant-numeric: tabular-nums;
}
.tile-note {
  margin-left: 8px;
  font-size: inherit;
  font-weight: 400;
  color: var(--ink-3);
}
</style>
