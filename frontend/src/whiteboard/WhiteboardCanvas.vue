<script setup lang="ts">
// The whiteboard of one workspace. The top bar says whether it is saved; a
// failed save has its reason above the canvas.
import { h, markRaw, onBeforeUnmount, onMounted, ref } from 'vue';
import { onReturn, useConnection } from '../lib/connection';
import { useUiStore } from '../stores/ui';
import AppIcon from '../ui/AppIcon.vue';
import LoadingLines from '../ui/LoadingLines.vue';
import { useDrawing } from './drawing';

const props = defineProps<{ workspace: string }>();
const ui = useUiStore();
const connection = useConnection();
const host = ref<HTMLElement | null>(null);
const { phase, problem, state, open, save } = useDrawing(host, props.workspace);

const SAID = { saved: 'Saved', saving: 'Saving…', failed: 'Not saved' };
const status = markRaw(() => (phase.value === 'ready' ? h('span', { class: 'whiteboard-status', role: 'status' }, SAID[state.value]) : null));
onMounted(() => {
  ui.setTopbarActions(status);
  void open();
});
onReturn(() => { if (phase.value === 'failed') void open(); });
onBeforeUnmount(() => ui.clearTopbarActions(status));
</script>

<template>
  <div class="whiteboard">
    <div v-if="phase === 'ready' && problem" class="whiteboard__problem" role="alert">
      <AppIcon name="alert" />
      <p>The drawing was not saved. {{ problem }} What you drew is kept in this browser.</p>
      <button type="button" class="btn quiet" :disabled="state === 'saving'" @click="save()">Try again</button>
    </div>
    <div class="whiteboard__place">
      <div ref="host" class="whiteboard__canvas" />
      <LoadingLines v-if="phase === 'loading'" class="whiteboard__loading" />
      <p v-else-if="phase === 'failed' && connection.offline" class="whiteboard__state">The whiteboard could not be loaded.</p>
      <div v-else-if="phase === 'failed'" class="whiteboard__state" role="alert">
        <p>The whiteboard could not be loaded. {{ problem }}</p>
        <button type="button" class="btn quiet" @click="open()">Try again</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.whiteboard {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  background: var(--bg);
}
.whiteboard__problem {
  flex: none;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 7px 14px;
  border-bottom: 1px solid var(--rule);
  background: var(--tint-red);
  font-size: var(--fs-base);
}
.whiteboard__problem > svg {
  color: var(--err);
}
.whiteboard__problem > p {
  flex: 1 1 240px;
  margin: 0;
}
.whiteboard__place {
  position: relative;
  flex: 1;
  min-height: 0;
}
/* Over the canvas, which is empty until then. */
.whiteboard__loading {
  position: absolute;
  inset: 0;
  padding: 24px;
  background: var(--bg);
}
/* Excalidraw needs a place with a size of its own. */
.whiteboard__canvas {
  position: absolute;
  inset: 0;
}
.whiteboard__state {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  margin: 0;
  padding: 24px;
  background: var(--bg);
  color: var(--ink-3);
  text-align: center;
}
.whiteboard__state > p {
  max-width: 50ch;
  margin: 0;
}
</style>

<style src="./excalidraw.css"></style>
