<script setup lang="ts" generic="K extends string">
// The tabs of a page and what the open one holds. The address names the open
// tab, so a link can lead to it and a reload stays on it. Those of a whole page
// are in the bar beside its name. One alone is no choice and is not drawn.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useSize } from '../lib/useSize';
import InBar from './InBar.vue';
import { vMarker } from './motion';

const props = defineProps<{
  label: string;
  tabs: readonly { id: K; label: string }[];
  /** They are those of the whole page. */
  ofPage?: boolean;
}>();

const route = useRoute();
const router = useRouter();
const list = ref<HTMLElement | null>(null);

const open = computed(() => props.tabs.find((t) => t.id === route.query.tab) ?? props.tabs[0]);
const select = (id: K) => router.replace({ query: { ...route.query, tab: id } });

// In a narrow window not all tabs have room, and a link can lead to one beside those that are seen.
const chosen = () => list.value?.querySelector<HTMLElement>('[aria-selected="true"]');
// Only the line of tabs moves: the page opens at its top, whatever it has above them.
function bringIntoSight() {
  const tab = chosen()?.getBoundingClientRect();
  const bar = list.value?.getBoundingClientRect();
  if (tab && bar) list.value!.scrollLeft += tab.left + tab.width / 2 - (bar.left + bar.width / 2);
}
onMounted(bringIntoSight);
// The bar measures itself after that, and gives the tabs less room when it is tight.
const size = useSize(list);
watch([open, () => size.width], bringIntoSight, { flush: 'post' });

const STEPS: Record<string, (i: number, n: number) => number> = {
  ArrowRight: (i, n) => (i + 1) % n,
  ArrowLeft: (i, n) => (i - 1 + n) % n,
  Home: () => 0,
  End: (_, n) => n - 1,
};
async function onKey(e: KeyboardEvent) {
  const step = STEPS[e.key];
  if (!step) return;
  e.preventDefault();
  await select(props.tabs[step(props.tabs.indexOf(open.value), props.tabs.length)].id);
  await nextTick();
  chosen()?.focus();
}
</script>

<template>
  <InBar v-if="tabs.length > 1" place="beside" :off="!ofPage">
    <div ref="list" v-marker class="tabs page-tabs" :class="{ 'page-tabs--bar': ofPage }" role="tablist" :aria-label="label" @keydown="onKey">
      <button
        v-for="t in tabs" :key="t.id" type="button" class="tab" :class="{ on: t.id === open.id }" role="tab"
        :aria-selected="t.id === open.id" :tabindex="t.id === open.id ? 0 : -1" @click="select(t.id)"
      >{{ t.label }}</button>
    </div>
  </InBar>
  <div role="tabpanel" class="page-panel" :aria-label="open.label"><slot :tab="open.id" /></div>
</template>

<style scoped>
/* The ground of the open one stands at the edge of the page, as that of a card does. */
.page-tabs {
  min-height: var(--touch); /* what is pressed around a tab is not cut off */
  margin: 0 0 16px;
  overflow-x: auto;
  scrollbar-width: none;
}
.page-tabs--bar {
  min-width: 0;
  margin: 0;
  overflow-y: hidden;
}
.topbar--tight .page-tabs--bar > .tab {
  padding-inline: 7px;
  font-size: var(--fs-sm);
}
</style>
