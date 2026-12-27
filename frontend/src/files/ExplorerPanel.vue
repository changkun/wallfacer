<script setup lang="ts">
// The panel beside the board with the files of the workspace, and below them the comments on
// code and the prompts of the tasks that can still be changed. A narrow screen shows it in place
// of the board, until a file is chosen.
import { onScopeDispose, ref } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { hint } from '../ui/shortcuts';
import { getStored, setStored } from '../lib/storage';
import CodeComments from './CodeComments.vue';
import FileTree from './FileTree.vue';
import TaskPrompts from './TaskPrompts.vue';

const emit = defineEmits<{ close: [] }>();

const NARROW = '(max-width: 720px)';
const closeWhenNarrow = () => { if (window.matchMedia(NARROW).matches) emit('close'); };

const WIDTH_KEY = 'wallfacer-explorer-width';
const USUAL = 260;
const LEAST = 200;
// Drawn narrower than this, the panel closes.
const CLOSES = 150;
const most = () => Math.floor(window.innerWidth / 2);
const fit = (to: number) => Math.min(most(), Math.max(LEAST, to));
const width = ref(fit(Number(getStored(WIDTH_KEY)) || USUAL));

function resize(to: number) {
  width.value = fit(to);
  setStored(WIDTH_KEY, String(width.value));
}

const drag = ref<{ x: number; width: number } | null>(null);
function onMove(e: PointerEvent) {
  const to = drag.value!.width + e.clientX - drag.value!.x;
  if (to >= CLOSES) {
    resize(to);
    return;
  }
  endDrag();
  emit('close');
}
function startDrag(e: PointerEvent) {
  drag.value = { x: e.clientX, width: width.value };
  window.addEventListener('pointermove', onMove);
  window.addEventListener('pointerup', endDrag);
  window.addEventListener('pointercancel', endDrag);
}
function endDrag() {
  drag.value = null;
  window.removeEventListener('pointermove', onMove);
  window.removeEventListener('pointerup', endDrag);
  window.removeEventListener('pointercancel', endDrag);
}
onScopeDispose(endDrag);
</script>

<template>
  <aside class="explorer-panel" aria-label="Files" :style="{ width: `${width}px` }" @keydown.esc="$event.defaultPrevented || emit('close')">
    <header>
      <h2>Files</h2>
      <button type="button" class="icon-btn sm" aria-label="Close the files" :title="`Close the files (${hint('explorer')})`" @click="emit('close')">
        <AppIcon name="close" :size="14" />
      </button>
    </header>
    <FileTree class="explorer-panel__files" @chosen="closeWhenNarrow" />
    <CodeComments @chosen="closeWhenNarrow" />
    <TaskPrompts @chosen="closeWhenNarrow" />
    <div
      class="explorer-panel__edge" :class="{ on: drag }" role="separator" tabindex="0" aria-orientation="vertical"
      aria-label="Width of the files" :aria-valuenow="width" :aria-valuemin="LEAST" :aria-valuemax="most()"
      title="Drag to change the width; double-click for the usual one"
      @pointerdown.prevent="startDrag" @dblclick="resize(USUAL)"
      @keydown.left.prevent="resize(width - 20)" @keydown.right.prevent="resize(width + 20)"
    />
  </aside>
</template>

<style scoped>
.explorer-panel {
  position: relative;
  flex: none;
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  max-width: 50vw;
  overflow: hidden;
  background: var(--bg-sunk);
  border-right: 1px solid var(--rule);
}
.explorer-panel > header {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  box-sizing: border-box;
  height: 36px;
  padding: 0 6px 0 14px;
  border-bottom: 1px solid var(--rule);
}
.explorer-panel h2 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.explorer-panel__files {
  flex: 1;
  min-height: 0;
}
.explorer-panel__edge {
  position: absolute;
  inset: 0 0 0 auto;
  z-index: 1;
  width: 5px;
  cursor: col-resize;
  touch-action: none;
  transition: background var(--dur-hover);
}
.explorer-panel__edge:hover,
.explorer-panel__edge:focus-visible,
.explorer-panel__edge.on {
  outline: none;
  background: var(--rule-2);
}
@media (max-width: 720px) {
  .explorer-panel {
    /* The width that the person has chosen is for a wide screen. */
    width: 100% !important;
    max-width: none;
    border-right: none;
  }
  .explorer-panel__edge {
    display: none;
  }
}
</style>
