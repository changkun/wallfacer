<script setup lang="ts">
// The name of a group with its mark and how many things are in it.
import { computed } from 'vue';
import GroupMark from './GroupMark.vue';
import type { Group } from './groups';

const props = withDefaults(defineProps<{
  of: Group<unknown>;
  filtered: boolean;
  /** The tooltip of the number. */
  spent?: string;
  /** The element of the name: a heading, unless it stands where there can be none. */
  tag?: 'h2' | 'span';
}>(), { spent: undefined, tag: 'h2' });
const number = computed(() => { const { all, shown } = props.of; return props.filtered && all.length ? `${shown.length} of ${all.length}` : all.length; });
</script>

<template>
  <GroupMark :of="of" />
  <component :is="tag" class="group-name">{{ of.name }}</component>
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
