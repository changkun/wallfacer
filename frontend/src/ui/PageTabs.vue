<script setup lang="ts" generic="K extends string">
// The tabs of a page and what the open one holds. The address names the open
// tab, so a link can lead to it and a reload stays on it.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { vMarker } from './motion';

const props = defineProps<{
  label: string;
  /** With the names that links from elsewhere may still use for the tab. */
  tabs: readonly { id: K; label: string; also?: readonly string[] }[];
}>();

const route = useRoute();
const router = useRouter();
const list = ref<HTMLElement | null>(null);

const open = computed(() => props.tabs.find((t) => t.id === route.query.tab || t.also?.includes(String(route.query.tab))) ?? props.tabs[0]);
const select = (id: K) => router.replace({ query: { ...route.query, tab: id } });

// In a narrow window not all tabs have room, and a link can lead to one beside those that are seen.
const chosen = () => list.value?.querySelector<HTMLElement>('[aria-selected="true"]');
const bringIntoSight = () => chosen()?.scrollIntoView({ block: 'nearest', inline: 'center' });
onMounted(bringIntoSight);
watch(open, bringIntoSight, { flush: 'post' });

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
  <div ref="list" v-marker class="tabs page-tabs" role="tablist" :aria-label="label" @keydown="onKey">
    <button
      v-for="t in tabs" :key="t.id" type="button" class="tab" :class="{ on: t.id === open.id }" role="tab"
      :aria-selected="t.id === open.id" :tabindex="t.id === open.id ? 0 : -1" @click="select(t.id)"
    >{{ t.label }}</button>
  </div>
  <div role="tabpanel" class="page-panel" :aria-label="open.label"><slot :tab="open.id" /></div>
</template>

<style scoped>
.page-tabs {
  margin: 0 0 16px -10px;
  overflow-x: auto;
  scrollbar-width: none;
}
/* Closer together, so that those of Settings fit beside the navigation. */
@media (max-width: 1080px) {
  .page-tabs {
    gap: 0;
    margin-left: -8px;
  }
  .page-tabs > .tab {
    padding: 0 8px;
  }
}
</style>
