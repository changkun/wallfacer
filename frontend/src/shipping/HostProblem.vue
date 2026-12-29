<script setup lang="ts">
// Why nothing, or nothing new, is known of a repository on its host.
import { computed } from 'vue';
import type { ShippingProblem } from '../api/types.gen';
import LogoMark from '../ui/LogoMark.vue';
import { PROBLEM } from './facts';

const props = defineProps<{ problem: ShippingProblem }>();
const unconnected = computed(() => props.problem === 'not_connected' || props.problem === 'connection_ended');
</script>

<template>
  <p class="host-problem">
    <LogoMark v-if="problem !== 'not_read'" name="github" plain :size="16" />
    <span>{{ PROBLEM[problem] }}</span>
    <RouterLink v-if="unconnected" class="btn quiet lead" to="/settings?tab=github">Connect…</RouterLink>
  </p>
</template>

<style scoped>
.host-problem {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: var(--h-control);
  margin: 0;
  color: var(--ink-2);
}
.host-problem > .btn {
  margin-left: auto;
}
</style>
