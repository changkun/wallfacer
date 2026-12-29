<script setup lang="ts">
// What a version tag started on GitHub, each with its page there.
import type { WorkflowRun } from '../api/types.gen';
import { ago } from '../lib/format';
import { useNow } from '../lib/useNow';
import { CHECK } from './facts';
import ShippingRow from './ShippingRow.vue';

defineProps<{ runs: WorkflowRun[] }>();
const now = useNow();
</script>

<template>
  <ul aria-label="Workflows">
    <ShippingRow v-for="run in runs" :key="run.url" :dot="CHECK[run.state].dot" :name="run.name" :href="run.url" :fact="CHECK[run.state].text" :mark="ago(run.at, now)" />
  </ul>
</template>
