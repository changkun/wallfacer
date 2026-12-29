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
const when = computed(() => ago(props.deployment.at, now.value));
/** One that waits has its button at the end of the line, so the time is among the words. */
const line = computed(() => [
  fact.value.dot !== 'ok' && fact.value.text, props.deployment.commit.slice(0, 7), props.deployment.waits && when.value,
].filter(Boolean).join(' · '));
</script>

<template>
  <ShippingRow
    :dot="fact.dot" :state="fact.text" :name="deployment.environment" :href="deployment.url || undefined"
    :fact="line" :mark="deployment.waits ? undefined : when" :hint="dateTime(deployment.at, now)"
  >
    <a v-if="deployment.waits && deployment.url" class="btn quiet lead" :href="deployment.url" target="_blank" rel="noopener">Approve</a>
  </ShippingRow>
</template>
