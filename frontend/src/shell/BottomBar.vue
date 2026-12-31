<script setup lang="ts">
// The bar at the foot of a phone, with the pages that are used most, and the sheet for all
// others, each as an icon. While the page shows one thing (useOneThing) it is away, or has the parts of that
// (usePartsAtFoot). Beside it is the place for what a person does most there (FootButton).
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { oneThing, partsAtFoot, places } from '../ui/bar';
import { vMarker } from '../ui/motion';
import { useKeyboard } from '../lib/keyboard';
import { useUiStore } from '../stores/ui';
import { useBranchesStore } from './branches';
import { PHONE_PAGES, entryAt, pageOf } from './nav';
import type { PageSign } from '../ui/pageSign';
import { usePageSigns } from './pageSigns';
import PageTile from './PageTile.vue';
import { t } from '../i18n';

const route = useRoute();
const ui = useUiStore();
const branches = useBranchesStore();
branches.follow();
const signs = usePageSigns();
/** The buttons for it are behind More. */
const atMore = computed<PageSign | undefined>(() => (branches.words ? { text: branches.words, waits: true } : undefined));

const { up: keyboard } = useKeyboard();
const { foot } = places;

// The plan is that of a project.
const current = computed(() => (pageOf(route)?.id === 'plan' ? PHONE_PAGES.find((p) => p.id === 'projects') : entryAt(PHONE_PAGES, route)));
</script>

<template>
  <div v-if="!oneThing || partsAtFoot" class="at-bottom" :class="{ 'at-bottom--away': keyboard }">
    <nav v-if="partsAtFoot" key="parts" v-marker class="bottom-bar" :aria-label="partsAtFoot.label">
      <PageTile
        v-for="p in partsAtFoot.parts" :key="p.id" class="bottom-bar__entry" bare :icon="p.icon" :label="p.label" :current="p.id === partsAtFoot.open"
        :sign="p.waits ? { text: t('{0} waiting', p.waits), count: p.waits } : undefined" @click="partsAtFoot.choose(p.id)"
      />
    </nav>
    <nav v-else key="pages" v-marker class="bottom-bar" aria-label="Main pages">
      <PageTile v-for="p in PHONE_PAGES" :key="p.id" class="bottom-bar__entry" bare :icon="p.icon" :label="p.label" :to="p.to" :current="p === current" :sign="signs[p.id]" />
      <PageTile class="bottom-bar__entry" bare icon="menu" label="More" :current="!current" :sign="atMore" aria-haspopup="dialog" :aria-expanded="ui.showMore" @click="ui.showMore = true" />
    </nav>
    <div ref="foot" class="at-bottom__beside" />
  </div>
</template>

<style scoped>
.at-bottom {
  position: absolute;
  inset: auto var(--phone-side) var(--foot-gap);
  display: flex;
  justify-content: center;
  gap: 8px;
  isolation: isolate; /* what fades the page out lies between that and the bar */
  pointer-events: none;
  animation: fade var(--dur-in) var(--ease-fluid);
  transition: opacity var(--dur-in) var(--ease-fluid), visibility var(--dur-in);
}
.at-bottom > * {
  pointer-events: auto;
}
.at-bottom--away {
  visibility: hidden;
  opacity: 0;
}
.bottom-bar {
  display: flex;
  flex: 1;
  box-sizing: border-box;
  height: var(--h-bottombar);
  min-width: 0;
  max-width: 440px;
  padding: 4px;
}
.bottom-bar__entry {
  flex: 1 1 0;
}
.at-bottom__beside:empty {
  display: none;
}
</style>
