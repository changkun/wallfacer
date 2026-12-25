<script setup lang="ts">
// The mark of Wallfacer: a wall of bricks around a person. It has colors of its own
// that no palette changes, and is drawn in brand.svg, from which the icon of the app
// is made too. Pressed, the bricks leave and are laid again, one after another. No
// working screen shows it.
import { ref } from 'vue';
import drawing from './brand.svg?raw';

withDefaults(defineProps<{ size?: number }>(), { size: 16 });

const runs = ref(false);
// The bricks end before the person does.
function ended(event: AnimationEvent): void {
  if ((event.target as Element).classList.contains('person')) runs.value = false;
}
</script>

<template>
  <!-- eslint-disable vue/no-v-html -- the markup is the drawing beside this file -->
  <button
    type="button" class="mark" :class="{ 'mark--runs': runs }" :style="{ width: `${size}px`, height: `${size}px` }"
    aria-label="Play the animation of the logo" @click="runs = true" @animationend="ended" v-html="drawing"
  />
  <!-- eslint-enable vue/no-v-html -->
</template>

<style scoped>
.mark {
  flex: none;
  padding: 0;
  border: none;
  border-radius: var(--r-lg);
  background: none;
  cursor: pointer;
}
.mark :deep(svg) {
  display: block;
}
.mark :deep(.wall path),
.mark :deep(.person) {
  transform-box: fill-box;
  transform-origin: center;
}
/* The way each brick leaves, in the order of the drawing: from the ground up. */
.mark :deep(.wall path) {
  --x: calc(1px * var(--side));
  --side: -1;
  translate: 0;
  transition: translate var(--dur-hover);
}
.mark :deep(.wall path:nth-child(2n)) { --side: 1; }
.mark :deep(.wall path:nth-child(-n + 2)) { --y: 1px; }
.mark :deep(.wall path:nth-child(n + 3)) { --y: 0px; }
.mark :deep(.wall path:nth-child(n + 5)) { --y: -1px; }
.mark:not(.mark--runs):hover :deep(.wall path) {
  translate: calc(var(--x) * 1.5) calc(var(--y) * 1.5);
}
.mark--runs :deep(.wall path) {
  animation: lay-again 0.85s both;
}
.mark--runs :deep(.wall path:nth-child(2)) { animation-delay: 0.07s; }
.mark--runs :deep(.wall path:nth-child(3)) { animation-delay: 0.14s; }
.mark--runs :deep(.wall path:nth-child(4)) { animation-delay: 0.21s; }
.mark--runs :deep(.wall path:nth-child(5)) { animation-delay: 0.28s; }
.mark--runs :deep(.wall path:nth-child(6)) { animation-delay: 0.35s; }
.mark--runs :deep(.person) {
  animation: wait-inside 1.3s;
}
</style>
