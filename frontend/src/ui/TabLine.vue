<script setup lang="ts" generic="K extends string">
// A line of tabs, of which one is open. The arrow keys go from one to the next. What each
// holds is up to whoever draws the line.
import { computed, onMounted, ref, watch } from 'vue';
import { useSize } from '../lib/useSize';
import { vGoesOn } from './goesOn';
import { vMarker } from './motion';

export interface Tab<Id extends string = string> {
  id: Id;
  label: string;
  /** How many things in it wait for the person. */
  waits?: number;
}

const props = defineProps<{
  label: string;
  tabs: readonly Tab<K>[];
  /** The open one, or none while the page shows something beside them. */
  modelValue: K | undefined;
}>();
const emit = defineEmits<{ 'update:modelValue': [tab: K] }>();
const list = ref<HTMLElement | null>(null);
/** The one that the keyboard comes to. */
const first = computed(() => props.modelValue ?? props.tabs[0]?.id);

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
watch([() => props.modelValue, () => size.width], bringIntoSight, { flush: 'post' });

const STEPS: Record<string, (i: number, n: number) => number> = {
  ArrowRight: (i, n) => (i + 1) % n,
  ArrowLeft: (i, n) => (i - 1 + n) % n,
  Home: () => 0,
  End: (_, n) => n - 1,
};
// Which one is open can be in the address, which changes a moment after the key.
let byKey = false;
function onKey(e: KeyboardEvent) {
  const step = STEPS[e.key];
  if (!step) return;
  e.preventDefault();
  byKey = true;
  emit('update:modelValue', props.tabs[step(props.tabs.findIndex((t) => t.id === first.value), props.tabs.length)].id);
}
watch(() => props.modelValue, () => {
  if (byKey) chosen()?.focus();
  byKey = false;
}, { flush: 'post' });
</script>

<template>
  <div ref="list" v-marker v-goes-on class="tabs tab-line" role="tablist" :aria-label="label" @keydown="onKey">
    <button
      v-for="tab in tabs" :key="tab.id" type="button" class="tab" :class="{ on: tab.id === modelValue }" role="tab"
      :aria-selected="tab.id === modelValue" :tabindex="tab.id === first ? 0 : -1" @click="emit('update:modelValue', tab.id)"
    >{{ tab.label }}<span v-if="tab.waits" class="tab-line__waits" :title="t('{0} waiting', tab.waits)">{{ tab.waits }}</span></button>
  </div>
</template>

<style scoped>
.tab-line {
  min-width: 0;
  overflow: auto hidden;
  scrollbar-width: none;
}
@media (max-width: 860px) {
  .tab-line {
    min-height: var(--touch); /* what is pressed around a tab is not cut off */
  }
}
/* As at the entry of a page. */
.tab-line__waits {
  box-sizing: border-box;
  min-width: 16px;
  padding: 0 4px;
  border-radius: var(--r-sm);
  background: var(--gold);
  color: var(--gold-fg);
  font-size: var(--fs-xs);
  font-variant-numeric: tabular-nums;
  line-height: 16px;
  text-align: center;
}
</style>
