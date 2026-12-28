<script setup lang="ts">
// A diagram of which a part is in sight, moved and scaled like the map of Plan.
import { computed, ref } from 'vue';
import { useView } from '../useView';
import { fit } from '../view';
import ViewTools from '../ViewTools.vue';
import DiagramFrame from './DiagramFrame.vue';
import type { Shown } from './frames';

const props = defineProps<{ shown: Shown }>();

/** Free around the diagram; above it are the buttons. */
const MARGIN = { side: 24, top: 52, bottom: 24 };
const STEP = 50;
const WAYS: Record<string, { x: number; y: number }> = {
  ArrowLeft: { x: STEP, y: 0 }, ArrowRight: { x: -STEP, y: 0 }, ArrowUp: { x: 0, y: STEP }, ArrowDown: { x: 0, y: -STEP },
};

const area = ref<HTMLElement | null>(null);
const { view, showAll, zoomBy, moveBy, pressed, on } = useView(area, {
  whole: (room) => fit([{ x: 0, y: 0 }, { x: props.shown.drawn.width, y: props.shown.drawn.height }], room, MARGIN, 2),
});
// Its size changes and not its scale, so that the words stay sharp.
const place = computed(() => ({
  transform: `translate(${view.value.x}px, ${view.value.y}px)`,
  width: `${props.shown.drawn.width * view.value.scale}px`,
  height: `${props.shown.drawn.height * view.value.scale}px`,
}));

function onKeydown(e: KeyboardEvent) {
  if (e.metaKey || e.ctrlKey || e.altKey) return;
  const way = WAYS[e.key];
  if (way) moveBy(way);
  else if (!pressed(e.key)) return;
  e.preventDefault();
}
</script>

<template>
  <div
    ref="area" class="movable-diagram" tabindex="0" role="group"
    aria-label="The arrow keys move the diagram, plus and minus change its size." @keydown="onKeydown" v-on="on"
  >
    <DiagramFrame :shown="shown" :style="place" />
    <ViewTools :zoom-by="zoomBy" :show-all="showAll" />
  </div>
</template>

<style scoped>
.movable-diagram {
  position: relative;
  height: 100%;
  overflow: hidden;
  cursor: grab;
  touch-action: none;
}
.movable-diagram:active {
  cursor: grabbing;
}
.movable-diagram:focus-visible {
  outline-offset: -2px;
}
</style>
