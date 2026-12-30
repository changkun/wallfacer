<script setup lang="ts">
// The bar at the foot of a phone, with the pages that are used most, and the sheet for all
// others. It is away while the page shows one thing (useOneThing) or the keyboard is up.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { oneThing } from '../ui/bar';
import { vMarker } from '../ui/motion';
import { useKeyboard } from '../lib/keyboard';
import { useUiStore } from '../stores/ui';
import { useBranchesStore } from './branches';
import { PHONE_PAGES, entryAt, pageOf } from './nav';
import type { PageSign } from '../ui/pageSign';
import { usePageSigns } from './pageSigns';
import PageTile from './PageTile.vue';

const route = useRoute();
const ui = useUiStore();
const branches = useBranchesStore();
branches.follow();
const signs = usePageSigns();
/** The buttons for it are behind More. */
const atMore = computed<PageSign | undefined>(() => (branches.words ? { text: branches.words, waits: true } : undefined));

const { up: keyboard } = useKeyboard();

// The plan is that of a project.
const current = computed(() => (pageOf(route)?.id === 'plan' ? PHONE_PAGES.find((p) => p.id === 'projects') : entryAt(PHONE_PAGES, route)));
</script>

<template>
  <nav v-if="!oneThing" v-marker class="bottom-bar frost frost--float" :class="{ 'bottom-bar--away': keyboard }" aria-label="Main pages">
    <PageTile v-for="p in PHONE_PAGES" :key="p.id" class="bottom-bar__entry" :icon="p.icon" :label="p.label" :to="p.to" :current="p === current" :sign="signs[p.id]" />
    <PageTile class="bottom-bar__entry" icon="menu" label="More" :current="!current" :sign="atMore" aria-haspopup="dialog" :aria-expanded="ui.showMore" @click="ui.showMore = true" />
  </nav>
</template>

<style scoped>
.bottom-bar {
  --frost-on: var(--bg-card);
  position: absolute;
  inset: auto 12px var(--foot-gap);
  display: flex;
  gap: 2px;
  box-sizing: border-box;
  height: var(--h-bottombar);
  max-width: 440px;
  margin: 0 auto;
  padding: 4px;
  border: 1px solid var(--rule);
  border-radius: var(--r-float);
  box-shadow: var(--sh-pop);
  animation: fade var(--dur-in) var(--ease-fluid);
  transition: opacity var(--dur-in) var(--ease-fluid), visibility var(--dur-in);
}
.bottom-bar--away {
  visibility: hidden;
  opacity: 0;
}
.bottom-bar__entry {
  flex: 1 1 0;
}
</style>
