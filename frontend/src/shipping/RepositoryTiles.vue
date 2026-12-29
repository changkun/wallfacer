<script setup lang="ts">
// The repositories of a workspace that has several, each with how it stands. The page below
// is about the one that is chosen, which the address names.
import type { RouteLocationRaw } from 'vue-router';
import { count } from '../lib/format';
import MarkTile from '../ui/MarkTile.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { releases } from './answer';
import { branchFact, GLYPH_OF, type Repository } from './facts';

defineProps<{ repositories: Repository[]; chosen: string; linkOf: (repository: Repository) => RouteLocationRaw }>();

function sizeOf(r: Repository): string {
  if (!releases(r)) return r.branch;
  return r.waiting_total ? `${count(r.waiting_total)} unreleased` : 'Released';
}
</script>

<template>
  <nav class="tiles" aria-label="Repositories">
    <RouterLink v-for="r in repositories" :key="r.folder" class="tile" :to="linkOf(r)" replace :aria-current="r.folder === chosen ? 'true' : undefined">
      <MarkTile class="tile__mark" :name="r.name" icon="shipping" :size="30" />
      <span class="tile__name" :title="r.name">{{ r.name }}</span>
      <StateGlyph v-if="branchFact(r)" :glyph="GLYPH_OF[branchFact(r)!.dot]" :label="branchFact(r)!.text" :size="14" />
      <span class="tile__size">{{ sizeOf(r) }}</span>
    </RouterLink>
  </nav>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(165px, 1fr));
  gap: 8px;
  margin-bottom: 26px;
}
.tile {
  display: grid;
  grid-template-columns: auto auto minmax(14px, 1fr);
  align-items: center;
  gap: 0 8px;
  min-width: 0;
  padding: 7px 10px 7px 8px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  color: var(--ink);
  font-size: var(--fs-base);
  text-decoration: none;
  transition: background-color var(--dur-hover);
}
.tile:hover {
  background: var(--bg-hover);
}
.tile[aria-current] {
  border-color: transparent;
  background: var(--bg-active);
}
.tile__mark {
  grid-row: span 2;
}
.tile__name,
.tile__size {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tile__name {
  font-weight: var(--fw-medium);
}
.tile__size {
  grid-column: 2 / -1;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
