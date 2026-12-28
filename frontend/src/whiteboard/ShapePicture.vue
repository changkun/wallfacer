<script setup lang="ts">
// How a ready shape looks, drawn by Excalidraw as it will be in the drawing.
import { ref, watchEffect } from 'vue';
import type { Ready, Stock } from './stock';

const props = defineProps<{ shape: Ready; picture: Stock['picture']; dark: boolean }>();
const place = ref<HTMLElement | null>(null);

watchEffect(async (onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  const drawn = await props.picture(props.shape, props.dark);
  if (current) place.value?.replaceChildren(drawn);
}, { flush: 'post' });
</script>

<template>
  <span ref="place" class="shape-picture" aria-hidden="true" />
</template>

<style scoped>
.shape-picture {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 48px;
  pointer-events: none;
}
.shape-picture > :deep(svg) {
  max-width: 100%;
  max-height: 100%;
}
</style>
