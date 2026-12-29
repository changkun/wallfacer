<script setup lang="ts">
// Puts its slot into a rendered text, below the block that a line is in.
import { nextTick, onBeforeUnmount, shallowRef, watch } from 'vue';
import { blockAt, blocksOf, placeBelow } from './textLines';

const props = defineProps<{
  /** The rendered text. */
  root: HTMLElement;
  /** What it is rendered from. A new one leaves nothing of what was put into the old one. */
  html: string;
  line: number;
}>();

const place = shallowRef<HTMLElement | null>(null);
let above: HTMLElement | undefined;
watch(() => [props.root, props.html, props.line], async () => {
  await nextTick();
  const block = blockAt(blocksOf(props.root), props.line)?.el;
  if (block === above && place.value?.isConnected) return;
  const old = place.value;
  above = block;
  place.value = block ? placeBelow(block) : null;
  // What the person writes is in the new place before the old one goes.
  await nextTick();
  old?.remove();
}, { immediate: true });
onBeforeUnmount(() => place.value?.remove());
</script>

<template>
  <Teleport v-if="place" :to="place"><slot /></Teleport>
</template>
