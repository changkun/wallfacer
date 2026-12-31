<script setup lang="ts" generic="K extends string">
// The tabs of a page and what the open one holds. The address names the open
// tab, so a link can lead to it and a reload stays on it. Those of a whole page
// are in the bar beside its name. One alone is no choice and is not drawn.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import InBar from './InBar.vue';
import TabLine from './TabLine.vue';

const props = defineProps<{
  label: string;
  tabs: readonly { id: K; label: string }[];
  /** They are those of the whole page. */
  ofPage?: boolean;
}>();

const route = useRoute();
const router = useRouter();

const open = computed(() => props.tabs.find((t) => t.id === route.query.tab) ?? props.tabs[0]);
const select = (id: K) => router.replace({ query: { ...route.query, tab: id } });
</script>

<template>
  <InBar v-if="tabs.length > 1" place="beside" :off="!ofPage">
    <TabLine class="page-tabs" :class="{ 'page-tabs--bar': ofPage }" :label="label" :tabs="tabs" :model-value="open.id" @update:model-value="select" />
  </InBar>
  <div role="tabpanel" class="page-panel" :aria-label="open.label"><slot :tab="open.id" /></div>
</template>

<style scoped>
/* Their words begin where what is below them does, and the ground of the open one before that. */
.page-tabs {
  min-height: var(--touch); /* what is pressed around a tab is not cut off */
  margin: 0 -10px 16px;
}
.page-tabs--bar {
  margin: 0;
}
.topbar--tight .page-tabs--bar > :deep(.tab) {
  padding-inline: 7px;
  font-size: var(--fs-sm);
}
/* Those that begin a tight bar over a page. On a phone they lie on a piece, whose edge stands there. */
.topbar--tight:has(> .topbar__name:first-child) .page-tabs--bar:first-child {
  margin-left: -9px;
}
@media (max-width: 860px) {
  .page-tabs,
  .topbar--tight:has(> .topbar__name:first-child) .page-tabs--bar:first-child {
    margin-inline: 0;
  }
}
</style>
