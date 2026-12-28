<script setup lang="ts">
// The last deployment to one environment: which commit, and what became of it.
import { computed } from 'vue';
import type { ShippingDeployment } from '../api/types.gen';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { deployedFact } from './facts';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ deployment: ShippingDeployment }>();
const now = useNow();
const fact = computed(() => deployedFact(props.deployment));
</script>

<template>
  <ShippingRow
    :dot="fact.dot" :state="fact.text" :name="deployment.environment" :href="deployment.url || undefined"
    :mark="deployment.commit.slice(0, 8)" :fact="`${fact.text} · ${ago(deployment.at, now)}`" :hint="dateTime(deployment.at, now)"
  >
    <a v-if="deployment.waits && deployment.url" class="btn quiet" :href="deployment.url" target="_blank" rel="noopener">Approve</a>
  </ShippingRow>
</template>
