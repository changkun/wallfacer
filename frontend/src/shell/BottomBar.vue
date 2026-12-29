<script setup lang="ts">
// The bar at the foot of a phone, with the pages that are used most, and the rail for all
// others. It is away while the page shows one thing (useOneThing) or the keyboard is up.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { oneThing } from '../ui/bar';
import { vMarker } from '../ui/motion';
import { useKeyboard } from '../lib/keyboard';
import { PHONE, useMedia } from '../lib/useSize';
import { useUiStore } from '../stores/ui';
import { useBranchesStore } from './branches';
import { PHONE_PAGES, pageOf } from './nav';
import { usePageSigns, type PageSign } from './pageSigns';
import PageTile from './PageTile.vue';

const route = useRoute();
const ui = useUiStore();
const branches = useBranchesStore();
const signs = usePageSigns();
/** The buttons for it are behind More. */
const atMore = computed<PageSign | undefined>(() => (branches.words ? { text: branches.words, waits: true } : undefined));

const phone = useMedia(PHONE);
const { up: keyboard } = useKeyboard();

const current = computed(() => PHONE_PAGES.find((p) => p.id === pageOf(route)?.id));
</script>

<template>
  <nav v-if="phone && !oneThing" v-marker class="bottom-bar frost frost--float" :class="{ 'bottom-bar--away': keyboard }" aria-label="Main pages">
    <PageTile v-for="p in PHONE_PAGES" :key="p.id" class="bottom-bar__entry" :icon="p.icon" :label="p.label" :to="p.to" :current="p === current" :sign="signs[p.id]" />
    <PageTile class="bottom-bar__entry" icon="menu" label="More" :current="!current" :sign="atMore" :aria-expanded="ui.railOpen" @click="ui.railOpen = true" />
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
