<script setup lang="ts">
// The types of the search as one row of choices. The field changes them with ←
// and → as well, so a press here leaves the focus where it is.
import { nextTick, ref, watch } from 'vue';
import { vMarker } from '../ui/motion';
import { PALETTE_TYPES, type PaletteType } from './usePaletteRows';

const chosen = defineModel<PaletteType>({ required: true });
const list = ref<HTMLElement | null>(null);

/** Goes to the next or the previous one, round the ends. */
function step(by: number) {
  const at = PALETTE_TYPES.findIndex((t) => t.id === chosen.value);
  chosen.value = PALETTE_TYPES[(at + by + PALETTE_TYPES.length) % PALETTE_TYPES.length].id;
}
defineExpose({ step });

const radio = () => list.value?.querySelector<HTMLElement>('[aria-checked="true"]');
// On a narrow screen the row is longer than the panel.
watch(chosen, () => radio()?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' }), { flush: 'post' });

const STEPS: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 };
async function onKey(e: KeyboardEvent) {
  if (!STEPS[e.key]) return;
  e.preventDefault();
  step(STEPS[e.key]);
  await nextTick();
  radio()?.focus();
}
</script>

<template>
  <div ref="list" v-marker class="palette-types" role="radiogroup" aria-label="Type" @keydown="onKey">
    <button
      v-for="t in PALETTE_TYPES" :key="t.id" type="button" class="palette-type" role="radio"
      :aria-checked="t.id === chosen" :tabindex="t.id === chosen ? 0 : -1" @click="chosen = t.id"
    >{{ t.label }}</button>
  </div>
</template>

<style scoped>
.palette-types {
  display: flex;
  flex: none;
  gap: 4px;
  /* It scrolls from edge to edge of the panel. */
  margin-inline: calc(-1 * var(--palette-inset));
  padding-inline: var(--palette-inset);
  overflow-x: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
  /* The next one shows a little when the chosen one is at the edge. */
  scroll-padding-inline: 60px;
}
.palette-types::-webkit-scrollbar {
  display: none;
}
.palette-type {
  flex: none;
  height: var(--h-control);
  padding: 0 11px;
  border-radius: var(--r-sm);
  color: var(--ink-2);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  transition:
    background var(--dur-hover),
    color var(--dur-hover);
}
.palette-type:hover {
  color: var(--ink);
}
.palette-type[aria-checked='true'] {
  color: var(--ink);
}
/* Inside, because the row cuts off what is around it. */
.palette-type:focus-visible {
  outline-offset: -2px;
}
</style>
