<script setup lang="ts">
// The repositories of a workspace that has several, each with how it stands. The page below
// is about the one that is chosen, which the address names.
import type { RouteLocationRaw } from 'vue-router';
import StateGlyph from '../ui/StateGlyph.vue';
import { amountOf, readyOf, releases } from './answer';
import { branchFact, GLYPH_OF, type Repository } from './facts';

defineProps<{ repositories: Repository[]; chosen: string; linkOf: (repository: Repository) => RouteLocationRaw }>();
</script>

<template>
  <nav class="repositories" aria-label="Repositories">
    <RouterLink v-for="r in repositories" :key="r.folder" class="tab" :to="linkOf(r)" replace :aria-current="r.folder === chosen ? 'true' : undefined">
      <StateGlyph v-if="branchFact(r)" :glyph="GLYPH_OF[branchFact(r)!.dot]" :label="branchFact(r)!.text" />
      {{ r.name }}
      <span v-if="releases(r) && r.waiting_total" class="repositories__size">{{ amountOf(readyOf(r).changes) }}</span>
    </RouterLink>
  </nav>
</template>

<style scoped>
/* The first begins where the page does, and its ground beside that. */
.repositories {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
  margin-inline: -10px;
}
.repositories > .tab {
  gap: 8px;
  text-decoration: none;
}
.repositories > .tab[aria-current] {
  background: var(--bg-active);
  color: var(--ink);
}
@media (max-width: 860px) {
  .repositories {
    row-gap: 10px;
  }
}
.repositories__size {
  color: var(--ink-3);
  font-weight: 400;
}
</style>
