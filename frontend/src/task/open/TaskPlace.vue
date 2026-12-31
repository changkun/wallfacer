<script setup lang="ts">
// Where an open task is: see place.ts. The panel goes from the top of the window to its foot and has a
// head of its own, so the bar ends before it. Its edge at the left is pulled.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, watchEffect } from 'vue';
import { asideWidth, panelLeft, panelRoom, vAside } from '../../ui/asidePane';
import { bringIntoView } from '../../ui/motion';
import PaneEdge from '../../ui/PaneEdge.vue';
import { useEdge } from '../../ui/pull';
import { LEAST, useTaskPlaceStore } from './place';

/** From the edges of the page, and how much of that stays free. */
const GAP = 8;
const LEFT = 240;

const props = defineProps<{ /** The task that is shown, once it is known. */ of?: string }>();
const place = useTaskPlaceStore();
const box = ref<HTMLElement | null>(null);

/** The width of the page, and 0 while it is not known, and where it ends in the window. */
const space = ref(0);
const right = ref(innerWidth);
let sizes: ResizeObserver | undefined;
onMounted(() => {
  const page = box.value!.parentElement!;
  const measure = () => { space.value = page.clientWidth; right.value = page.getBoundingClientRect().right; };
  measure();
  if (typeof ResizeObserver === 'undefined') return;
  sizes = new ResizeObserver(measure);
  sizes.observe(page);
});
onBeforeUnmount(() => sizes?.disconnect());

const most = () => (space.value ? Math.max(LEAST, space.value - LEFT) : 1200);
const width = computed(() => Math.min(place.width, most()));
const edge = useEdge({ size: width, least: LEAST, most, upright: true, after: true, resize: (to) => { place.width = Math.round(Math.min(most(), Math.max(LEAST, to))); }, done: place.keep, reset: place.reset });

watchEffect(() => {
  panelRoom.value = place.whole ? 0 : width.value + GAP;
  panelLeft.value = right.value - panelRoom.value;
});
onBeforeUnmount(() => { panelRoom.value = 0; });

// The card that leads to it is marked, and the panel may cover it.
watch(() => !place.whole && props.of, async (of) => {
  await nextTick();
  const card = of && box.value?.parentElement?.querySelector('[aria-current="true"]')?.closest('article, li');
  if (card) bringIntoView(card, { block: 'nearest', inline: 'nearest' });
}, { immediate: true, flush: 'post' });
</script>

<template>
  <div
    ref="box" v-aside="!place.whole" class="task-place" :class="place.whole ? 'task-place--whole' : ['task-place--panel', { 'task-place--low': !asideWidth }]"
    :style="place.whole ? undefined : { width: `${width}px` }"
  >
    <slot />
    <PaneEdge v-if="!place.whole" :edge="edge" label="Task width" />
  </div>
</template>

<style scoped>
.task-place {
  position: absolute;
  inset: 0;
}
/* It floats over the page, which goes on beside it. */
.task-place--panel {
  inset: 8px 8px 8px auto;
  z-index: var(--z-panel);
  box-sizing: border-box;
  border: 1px solid var(--rule);
  border-radius: var(--r-float);
  background: var(--bg);
  box-shadow: var(--sh-pop);
  animation: enter var(--dur-in) var(--ease-fluid);
}
/* A panel docked at the right of the page or above it has the place at the top. */
.task-place--low {
  top: max(8px, var(--under-bar));
}
.task-place--panel > :deep(*) {
  --under-bar: 0px;
  --foot-room: 0px;
  --write-below: 15px; /* with the 9px to the edge of the page, on one line with the field of a chat */
}
.task-place--panel > .pane-edge {
  position: absolute;
  inset: 16px auto 16px -4px;
  margin: 0;
}
</style>
