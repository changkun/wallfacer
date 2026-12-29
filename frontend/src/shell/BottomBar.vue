<script setup lang="ts">
// The bar at the foot of a phone, with the pages that are used most, and the rail for all
// others. It is away while the page shows one thing (useOneThing) or the keyboard is up.
import { computed } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { oneThing } from '../ui/bar';
import { vMarker } from '../ui/motion';
import { useKeyboard } from '../lib/keyboard';
import { PHONE, useMedia } from '../lib/useSize';
import { useUiStore } from '../stores/ui';
import { useBranchesStore } from './branches';
import { PHONE_PAGES, pageOf } from './nav';
import PageSign from './PageSign.vue';
import { spoken, usePageSigns, type PageSign as Sign } from './pageSigns';

const route = useRoute();
const ui = useUiStore();
const branches = useBranchesStore();
const signs = usePageSigns();
/** The buttons for it are behind More. */
const atMore = computed<Sign | undefined>(() => (branches.words ? { text: branches.words, tone: 'waits' } : undefined));

const phone = useMedia(PHONE);
const { up: keyboard } = useKeyboard();

const current = computed(() => PHONE_PAGES.find((p) => p.id === pageOf(route)?.id));
</script>

<template>
  <nav v-if="phone && !oneThing" v-marker class="bottom-bar frost frost--float" :class="{ 'bottom-bar--away': keyboard }" aria-label="Main pages">
    <RouterLink
      v-for="page in PHONE_PAGES" :key="page.id" :to="page.to" class="bottom-bar__entry" :aria-current="page === current ? 'page' : undefined"
      :aria-label="spoken(page.label, signs[page.id])"
    >
      <AppIcon :name="page.icon" :size="20" />
      <span>{{ page.label }}</span>
      <PageSign v-if="signs[page.id]" class="bottom-bar__sign" :sign="signs[page.id]!" />
    </RouterLink>
    <button
      type="button" class="bottom-bar__entry" :aria-expanded="ui.railOpen" :aria-current="current ? undefined : 'true'"
      :aria-label="spoken('More', atMore)" @click="ui.railOpen = true"
    >
      <AppIcon name="menu" :size="20" />
      <span>More</span>
      <PageSign v-if="atMore" class="bottom-bar__sign" :sign="atMore" />
    </button>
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
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  min-width: 0;
  border-radius: calc(var(--r-float) - 5px);
  color: var(--ink-3);
  font-size: var(--fs-10);
  font-weight: var(--fw-medium);
  line-height: 1.2;
  text-decoration: none;
  white-space: nowrap;
}
.bottom-bar__entry[aria-current] {
  color: var(--ink);
}
.bottom-bar__sign {
  position: absolute;
  top: 4px;
  left: calc(50% + 6px);
}
</style>
