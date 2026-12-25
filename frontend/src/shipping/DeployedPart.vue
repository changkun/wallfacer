<script setup lang="ts">
// Which commit runs where, as the host was told by whoever deploys it.
import { computed } from 'vue';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import ShippingRow from './ShippingRow.vue';
import ShippingSection from './ShippingSection.vue';
import { deployedFact, type Repository } from './facts';

const props = defineProps<{ repository: Repository }>();
const now = useNow();
const rows = computed(() => props.repository.deployed.map((d) => ({ ...d, ...deployedFact(d) })));
</script>

<template>
  <ShippingSection v-if="rows.length" title="Deployed">
    <ShippingRow
      v-for="d in rows" :key="d.environment" :dot="d.dot" :state="d.text" :name="d.environment" :href="d.url || undefined"
      :mark="d.commit.slice(0, 8)" :fact="`${d.text} · ${ago(d.at, now)}`" :hint="dateTime(d.at, now)"
    >
      <a v-if="d.waits && d.url" class="btn quiet" :href="d.url" target="_blank" rel="noopener">Approve</a>
    </ShippingRow>
  </ShippingSection>
</template>
