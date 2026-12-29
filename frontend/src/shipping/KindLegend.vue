<script setup lang="ts">
// Which color stands for which kind of commit, and how many there are of it.
import { count } from '../lib/format';
import type { Part } from './kinds';

defineProps<{ parts: Part[]; /** The names are enough, because each bar has numbers of its own. */ plain?: boolean }>();
</script>

<template>
  <p class="kinds">
    <span v-for="part in parts" :key="part.name"><i :style="{ background: part.hue }" />{{ part.name }}<b v-if="!plain">{{ ' ' }}{{ count(part.commits) }}</b></span>
  </p>
</template>

<style scoped>
.kinds {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin: 0;
  color: var(--ink-2);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.kinds b {
  color: var(--ink-3);
  font-weight: inherit;
}
.kinds i {
  display: inline-block;
  width: 8px;
  height: 8px;
  margin-right: 6px;
  border-radius: var(--r-xs);
}
</style>
