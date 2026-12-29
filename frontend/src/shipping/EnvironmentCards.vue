<script setup lang="ts">
// Where a repository is deployed: for each environment what became of the last deployment, and
// of which commit.
import type { ShippingDeployment } from '../api/types.gen';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { deployedFact, GLYPH_OF } from './facts';

defineProps<{ deployed: ShippingDeployment[] }>();
const now = useNow();
</script>

<template>
  <ul class="environments" aria-label="Deployments">
    <li v-for="d in deployed" :key="d.environment">
      <component :is="d.url ? 'a' : 'div'" class="environment" :href="d.url || undefined" :target="d.url ? '_blank' : undefined" rel="noopener" :title="dateTime(d.at, now)">
        <StateGlyph :glyph="GLYPH_OF[deployedFact(d).dot]" :label="deployedFact(d).text" />
        <span class="environment__name">{{ d.environment }}<AppIcon v-if="d.url" name="external" :size="12" /></span>
        <span class="environment__about">{{ d.waits ? 'Waiting' : ago(d.at, now) }} · <code>{{ d.commit.slice(0, 7) }}</code></span>
      </component>
    </li>
  </ul>
</template>

<style scoped>
.environments {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin: 0 0 18px;
  padding: 0;
  list-style: none;
}
.environment {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 1px 9px;
  align-items: center;
  min-width: 170px;
  padding: 10px 14px 10px 12px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  color: var(--ink);
  font-size: var(--fs-base);
  text-decoration: none;
  transition: background-color var(--dur-hover);
}
a.environment:hover {
  background: var(--bg-hover);
}
.environment__name {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-weight: var(--fw-medium);
}
.environment__name > svg {
  color: var(--ink-3);
}
.environment__about {
  grid-column: 2;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
