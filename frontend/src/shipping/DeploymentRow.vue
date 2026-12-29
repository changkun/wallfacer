<script setup lang="ts">
// The last deployment to one environment: which commit, and what became of it.
import { computed } from 'vue';
import type { ShippingDeployment } from '../api/types.gen';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import CommitHash from './CommitHash.vue';
import { deployedFact } from './facts';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ folder: string; deployment: ShippingDeployment }>();
const now = useNow();
const fact = computed(() => deployedFact(props.deployment));
</script>

<template>
  <ShippingRow
    :dot="fact.dot" :name="deployment.environment" :href="deployment.url || undefined"
    :fact="`${fact.text} · ${ago(deployment.at, now)}`" :hint="dateTime(deployment.at, now)"
  >
    <CommitHash class="deployment__commit" :folder="folder" :commit="deployment.commit" />
    <a v-if="deployment.waits && deployment.url" class="btn quiet lead" :href="deployment.url" target="_blank" rel="noopener">Approve</a>
  </ShippingRow>
</template>

<style scoped>
.deployment__commit {
  margin-right: 10px;
  color: var(--ink-3);
}
</style>
