<script setup lang="ts">
// Where an open task is: see place.ts. The panel goes from the top of the window to its foot and has a
// head of its own, so the bar ends before it. Its edge at the left is pulled. So is its head, the element
// with data-grip: the panel then floats over the page, below the bar, and the page has all of its width.
// Let go near its place at the right, it is docked again.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, watchEffect } from 'vue';
import { asideWidth, panelEdge, panelLeft, panelRoom, vAside } from '../../ui/asidePane';
import { bringIntoView } from '../../ui/motion';
import PaneEdge from '../../ui/PaneEdge.vue';
import { useEdge, usePull } from '../../ui/pull';
import { LEAST, useTaskPlaceStore } from './place';

/** From the edges of the page, and how much of that stays free. */
const GAP = 8;
const LEFT = 240;
/** A panel that is let go so near to its place is docked. */
const NEAR = 32;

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

const widest = () => (space.value ? Math.max(LEAST, space.value - LEFT) : 1200);
const width = computed(() => Math.min(place.width, widest()));

const pulled = ref(false);
/** How far it is from its place, inside of the page. */
const away = computed(() => {
  const at = Math.max(0, Math.min(place.away, space.value ? space.value - width.value - 2 * GAP : Infinity));
  return pulled.value || at >= NEAR ? at : 0;
});

const most = () => (away.value && space.value ? Math.max(LEAST, Math.min(widest(), space.value - away.value - 2 * GAP)) : widest());
const edge = useEdge({
  size: width, least: LEAST, most, upright: true, after: true,
  resize(to) {
    // What is not pulled stands still, also when there was no room for all of the way.
    place.away = away.value;
    place.width = Math.round(Math.min(most(), Math.max(LEAST, to)));
  },
  done: place.keep,
  reset: place.reset,
});

watchEffect(() => {
  const docked = !place.whole && !away.value;
  panelRoom.value = docked ? width.value + GAP : 0;
  panelLeft.value = right.value - width.value - GAP - away.value;
  panelEdge.value = docked ? edge : undefined;
});
onBeforeUnmount(() => { panelRoom.value = 0; panelEdge.value = undefined; });

const PRESSED = 'a, button, input, textarea, select, summary, [contenteditable="true"], [role="button"], [role="textbox"], [tabindex]';
/** Whether it is the free room of the head. */
function isGrip({ target }: Event) {
  const nearest = (target as Element).closest(`${PRESSED}, [data-grip]`);
  return !place.whole && !!nearest?.hasAttribute('data-grip');
}
const pull = usePull();
function move(start: PointerEvent) {
  if (!isGrip(start)) return;
  const [before, from] = [place.away, away.value];
  pull(start, {
    slack: 4,
    escapes: true,
    move(dx) {
      pulled.value = true;
      place.away = Math.max(0, Math.round(from - dx));
    },
    end(canceled) {
      if (!pulled.value) return;
      // What it was moved to is where it is seen.
      const at = away.value;
      pulled.value = false;
      place.away = canceled ? before : at < NEAR ? 0 : at;
    },
  });
}
function dock(e: Event) {
  if (isGrip(e)) place.away = 0;
}

// The card that leads to it is marked, and the panel may cover it.
watch(() => !place.whole && props.of, async (of) => {
  await nextTick();
  const card = of && box.value?.parentElement?.querySelector('[aria-current="true"]')?.closest('article, li');
  if (card) bringIntoView(card, { block: 'nearest', inline: 'nearest' });
}, { immediate: true, flush: 'post' });
</script>

<template>
  <div
    ref="box" v-aside="!place.whole && !away" class="task-place"
    :class="place.whole ? 'task-place--whole' : ['task-place--panel', { 'task-place--low': away || !asideWidth, 'task-place--pulled': pulled }]"
    :style="place.whole ? undefined : { width: `${width}px`, right: `${GAP + away}px` }" @pointerdown="move" @dblclick="dock"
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
/* A panel docked at the right of the page or above it has the place at the top, and so has the bar over
   the page while this one is moved. */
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
  --reach-before: 6px;
  --reach-after: 5px;
  --line-ends: var(--r-float);
  inset: 0 auto 0 calc(-1px - var(--reach-before)); /* from inside of the border */
  margin: 0;
}
/* Its name can be pulled as well, and not what is pressed in it. */
.task-place--panel :deep([data-grip]) {
  cursor: grab;
  touch-action: none;
  -webkit-user-select: none;
  user-select: none;
}
.task-place--pulled {
  transition: top var(--dur-in) var(--ease-fluid); /* from beside the bar to below it */
}
.task-place--pulled :deep([data-grip]) {
  cursor: grabbing;
}
</style>
