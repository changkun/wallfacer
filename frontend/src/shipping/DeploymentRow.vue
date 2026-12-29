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
/** One that waits has its button at the end of the line, so the time is among the words. */
const when = computed(() => ago(props.deployment.at, now.value));
</script>

<template>
  <ShippingRow
    :dot="fact.dot" :state="fact.text" :name="deployment.environment" :href="deployment.url || undefined"
    :mark="deployment.waits ? undefined : when" :hint="dateTime(deployment.at, now)"
  >
    <template #fact><template v-if="fact.dot !== 'ok'">{{ fact.text }} · </template><CommitHash :folder="folder" :commit="deployment.commit" /><template v-if="deployment.waits"> · {{ when }}</template></template>
    <template v-if="deployment.waits && deployment.url" #default><a class="btn quiet lead" :href="deployment.url" target="_blank" rel="noopener">Approve</a></template>
  </ShippingRow>
</template>
