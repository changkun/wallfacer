<script setup lang="ts">
// Where a repository is deployed: for each environment what became of the last deployment, and
// of which commit. A press on a card opens the deployment on the host, where it has a page.
import type { ShippingDeployment } from '../api/types.gen';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import StateGlyph from '../ui/StateGlyph.vue';
import CommitHash from './CommitHash.vue';
import { deployedFact, GLYPH_OF } from './facts';

defineProps<{ folder: string; deployed: ShippingDeployment[] }>();
const now = useNow();
</script>

<template>
  <ul class="environments" aria-label="Deployments">
    <li v-for="d in deployed" :key="d.environment" class="environment" :title="dateTime(d.at, now)">
      <StateGlyph :glyph="GLYPH_OF[deployedFact(d).dot]" :label="deployedFact(d).text" />
      <a v-if="d.url" class="environment__name" :href="d.url" target="_blank" rel="noopener">{{ d.environment }}</a>
      <span v-else class="environment__name">{{ d.environment }}</span>
      <span class="environment__about">{{ d.waits ? 'Approve' : ago(d.at, now) }} · <CommitHash :folder="folder" :commit="d.commit" /></span>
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
  position: relative;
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
  transition: background-color var(--dur-hover);
}
.environment:has(> a):hover {
  background: var(--bg-hover);
}
.environment__name {
  color: inherit;
  font-weight: var(--fw-medium);
  text-decoration: none;
}
/* The link covers the card, so it is pressed anywhere but on the commit. */
a.environment__name::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--r-lg);
}
a.environment__name:focus-visible {
  outline: none;
}
a.environment__name:focus-visible::after {
  outline: 2px solid var(--focus-ring);
  outline-offset: 2px;
}
.environment__about {
  grid-column: 2;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
