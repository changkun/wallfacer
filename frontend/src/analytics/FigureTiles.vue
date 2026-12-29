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
  <dl class="card tiles">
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
  margin: 0;
}
.tile {
  padding: 12px 14px;
  /* The lines between the tiles; those at the outer edge fall on the border. */
  box-shadow: 1px 1px 0 0 var(--rule);
}
.tile dt {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.tile dd {
  margin: 4px 0 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-medium);
}
.tile-note {
  margin-left: 8px;
  font-size: var(--fs-sm);
  font-weight: 400;
  color: var(--ink-3);
}
</style>
