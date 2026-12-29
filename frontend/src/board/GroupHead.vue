<script setup lang="ts">
// The name of a group with its mark and how many tasks are in it.
import { computed } from 'vue';
import type { Column, Head } from './columns';
import GroupMark from './GroupMark.vue';

const props = defineProps<{
  of: Head & Column<unknown>;
  filtered: boolean;
  /** The tooltip of the number. */
  spent?: string;
}>();
const number = computed(() => { const { all, shown } = props.of; return props.filtered && all.length ? `${shown.length} of ${all.length}` : all.length; });
</script>

<template>
  <GroupMark :of="of" />
  <h2 class="group-name">{{ of.name }}</h2>
  <span class="group-count" :title="spent">{{ number }}</span>
</template>

<style scoped>
.group-name {
  margin: 0;
  overflow: hidden;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  color: var(--ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.group-count {
  flex: none;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
</style>
