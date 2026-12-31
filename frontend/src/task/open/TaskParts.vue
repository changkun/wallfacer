<script setup lang="ts">
// The parts of a task in the order in which they were added, below why its agent has split the
// work so. Those that were cancelled are one line at the end until somebody wants them.
import { computed } from 'vue';
import type { Task } from '../../api/types';
import { TASK_STATUS } from '../../lib/labels';
import FoldedPart from './FoldedPart.vue';
import PartRows from './PartRows.vue';

const props = defineProps<{ parts: Task[]; why?: string }>();
const cancelled = computed(() => props.parts.filter((p) => p.status === 'cancelled'));
const others = computed(() => props.parts.filter((p) => p.status !== 'cancelled'));
</script>

<template>
  <div>
    <p v-if="why" class="why">{{ why }}</p>
    <PartRows v-if="others.length" :parts="others" label="Parts" />
    <FoldedPart v-if="cancelled.length" :title="t('{0} cancelled', cancelled.length)"><PartRows :parts="cancelled" :label="TASK_STATUS.cancelled.label" /></FoldedPart>
  </div>
</template>

<style scoped>
.why {
  margin: 0 0 6px;
  color: var(--ink-2);
  line-height: 1.5;
  overflow-wrap: anywhere;
}
</style>
