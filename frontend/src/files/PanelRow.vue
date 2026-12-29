<script setup lang="ts">
// A row of a list below the files: a name, and a few facts about it.
defineProps<{ name: string; facts: string; /** Said when the pointer rests on the facts. */ more?: string }>();
</script>

<template>
  <button type="button" class="panel-row" :title="name">
    <span class="panel-row__name">{{ name }}</span>
    <span class="panel-row__facts" :title="more">{{ facts }}</span>
  </button>
</template>

<style scoped>
.panel-row {
  display: block;
  width: 100%;
  min-height: var(--touch);
  padding: 5px 8px 5px 30px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  cursor: pointer;
}
.panel-row:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.panel-row:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.panel-row > span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.panel-row__facts {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
