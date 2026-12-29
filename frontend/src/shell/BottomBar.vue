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
import { useNewTasks } from './useNewTasks';
import { useWaits } from './waits';

const route = useRoute();
const ui = useUiStore();
const branches = useBranchesStore();
const hasNewTasks = useNewTasks();

const phone = useMedia(PHONE);
const { up: keyboard } = useKeyboard();

const current = computed(() => PHONE_PAGES.find((p) => p.id === pageOf(route)?.id));
const waits = useWaits();
/** What an entry has besides its name: a number, or a dot alone. */
const more = computed<Record<string, { text: string; count?: number } | undefined>>(() => ({
  ...waits.value, board: waits.value.board ?? (hasNewTasks.value ? { text: 'New tasks' } : undefined),
}));
</script>

<template>
  <nav v-if="phone && !oneThing" v-marker class="bottom-bar frost frost--float" :class="{ 'bottom-bar--away': keyboard }" aria-label="Main pages">
    <RouterLink
      v-for="page in PHONE_PAGES" :key="page.id" :to="page.to" class="bottom-bar__entry" :aria-current="page === current ? 'page' : undefined"
      :aria-label="more[page.id] ? `${page.label}, ${more[page.id]!.text}` : undefined"
    >
      <AppIcon :name="page.icon" :size="20" />
      <span>{{ page.label }}</span>
      <span v-if="more[page.id]?.count" class="bottom-bar__count" aria-hidden="true">{{ more[page.id]!.count }}</span>
      <span v-else-if="more[page.id]" class="bottom-bar__dot" />
    </RouterLink>
    <button
      type="button" class="bottom-bar__entry" :aria-expanded="ui.railOpen" :aria-current="current ? undefined : 'true'"
      :aria-label="branches.words ? `More, ${branches.words}` : undefined" @click="ui.railOpen = true"
    >
      <AppIcon name="menu" :size="20" />
      <span>More</span>
      <span v-if="branches.words" class="bottom-bar__dot bottom-bar__dot--waits" />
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
.bottom-bar__count,
.bottom-bar__dot {
  position: absolute;
  top: 4px;
  left: calc(50% + 6px);
}
.bottom-bar__count {
  min-width: 16px;
  box-sizing: border-box;
  padding: 0 4px;
  border-radius: var(--r-sm);
  background: var(--gold);
  color: var(--gold-fg);
  font-size: var(--fs-9);
  font-variant-numeric: tabular-nums;
  line-height: 16px;
  text-align: center;
}
.bottom-bar__dot {
  top: 5px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
}
/* The color of the buttons that More leads to. */
.bottom-bar__dot--waits {
  background: var(--gold);
}
</style>
