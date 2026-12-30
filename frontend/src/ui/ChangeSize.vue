<script setup lang="ts">
// How large a change is: the lines it adds and those it takes away, as one bar whose length
// grows with the size, and as numbers. The bar tells a small change from a large one in a
// row of many; ten times as many lines make it longer by a third.
import { computed } from 'vue';
import { tn } from '../i18n';
import { count, linesOf } from '../lib/format';

const props = defineProps<{ added: number; removed: number; files?: number; /** Without the bar, where there is little room. */ short?: boolean }>();
const LONGEST = 34;

const total = computed(() => props.added + props.removed);
const length = computed(() => Math.min(LONGEST, Math.max(6, Math.round((Math.log10(total.value + 1) / 3.2) * LONGEST))));
/** A side that has lines is never too thin to be seen. */
const green = computed(() => {
  if (!props.removed) return length.value;
  if (!props.added) return 0;
  return Math.min(length.value - 2, Math.max(2, Math.round((props.added / total.value) * length.value)));
});
const lines = computed(() => tn(props.added, '{0} line added, {1} removed', '{0} lines added, {1} removed', count(props.removed)));
const says = computed(() => (props.files ? tn(props.files, '{1} in {0} file', '{1} in {0} files', lines.value) : lines.value));
</script>

<template>
  <span class="size" role="img" :aria-label="says" :title="says">
    <span v-if="!short" class="size__bar">
      <span v-if="green" class="size__added" :style="{ width: `${green}px` }" />
      <span v-if="length > green" class="size__removed" :style="{ width: `${length - green}px` }" />
    </span>
    <span class="size__numbers">{{ linesOf(props) }}</span>
  </span>
</template>

<style scoped>
.size {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}
.size__bar {
  display: inline-flex;
  overflow: hidden;
  border-radius: var(--r-xs);
  gap: 2px;
}
.size__added,
.size__removed {
  height: 3px;
}
.size__added {
  background: var(--ok);
}
.size__removed {
  background: var(--err);
}
.size__numbers {
  display: inline-flex;
  gap: 5px;
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  color: var(--ink-3);
}
</style>
