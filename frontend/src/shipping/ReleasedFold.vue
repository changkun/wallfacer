<script setup lang="ts">
// What users have: the releases of each repository, and which commit runs where.
import { computed, onMounted } from 'vue';
import { date } from '../lib/format';
import { useNow } from '../lib/useNow';
import DeploymentRow from './DeploymentRow.vue';
import type { Repository } from './facts';
import ReleasedPart from './ReleasedPart.vue';
import ShippingFold from './ShippingFold.vue';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ repositories: Repository[] }>();
const open = defineModel<boolean>({ required: true });
const now = useNow();
const shown = computed(() => props.repositories.filter((r) => r.releases.length || r.deployed.length));

const about = computed(() => {
  if (shown.value.length > 1) return shown.value.flatMap((r) => (r.releases[0] ? `${r.name} ${r.releases[0].tag}` : [])).join(', ');
  const { releases = [], deployed = [] } = shown.value[0] ?? {};
  const failed = deployed.filter((d) => d.state === 'failed').map((d) => d.environment);
  const runs = deployed.filter((d) => d.state === 'passed').map((d) => d.environment);
  return [
    releases[0] && `${releases[0].tag}, ${date(releases[0].at, now.value)}`,
    failed.length ? `the deployment to ${failed.join(' and ')} failed` : runs.length && `deployed to ${runs.join(' and ')}`,
  ].filter(Boolean).join(' · ');
});

// What a new tag has started is why somebody looks here.
const FRESH_MS = 10 * 60_000;
onMounted(() => { if (shown.value.some((r) => Date.now() - Date.parse(r.releases[0]?.at ?? '') < FRESH_MS)) open.value = true; });
</script>

<template>
  <ShippingFold v-if="shown.length" v-model="open" title="Released" :about="about">
    <section v-for="r in shown" :key="r.folder" class="released" :aria-label="r.name">
      <h3 v-if="shown.length > 1">{{ r.name }}</h3>
      <ReleasedPart :repository="r" />
      <ShippingSection v-if="r.deployed.length" title="Deployed">
        <DeploymentRow v-for="d in r.deployed" :key="d.environment" :deployment="d" />
      </ShippingSection>
    </section>
  </ShippingFold>
</template>

<style scoped>
.released + .released {
  margin-top: 18px;
}
h3 {
  margin: 0;
  padding: 0 10px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.released :deep(.ship-section) {
  margin-top: 8px;
}
</style>
