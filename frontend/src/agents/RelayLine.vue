<script setup lang="ts">
// How a task runs through a workflow, in one line of a list: the names of its agents, those that
// work at the same time after each other, and an arrow to the next.
import { computed } from 'vue';
import type { Flow } from '../api/types';
import AppIcon from '../ui/AppIcon.vue';
import { agentOf, coordinationOf, legsOf, stagesOf } from './workflow';

const props = defineProps<{ flow: Flow }>();
const legs = computed(() => legsOf(stagesOf(props.flow.steps), coordinationOf(props.flow)));
</script>

<template>
  <span>
    <template v-for="(leg, i) in legs" :key="leg.steps[0].agent"><AppIcon v-if="i" class="relay-line__arrow" name="forward" :size="12" aria-hidden="true" /> {{ leg.steps.map(agentOf).join(', ') }}</template>
  </span>
</template>

<style scoped>
.relay-line__arrow {
  display: inline-block;
  margin: 0 2px 0 6px;
  vertical-align: -1px;
  color: var(--ink-4);
}
</style>
