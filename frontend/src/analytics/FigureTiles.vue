<script setup lang="ts">
// The few numbers of a tab that matter most, in one row.
defineProps<{ tiles: { name: string; value: string; exact?: string }[] }>();
</script>

<template>
  <dl class="card tiles">
    <div v-for="t in tiles" :key="t.name" class="tile" :title="t.exact">
      <dt>{{ t.name }}</dt>
      <dd>{{ t.value }}</dd>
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
</style>
