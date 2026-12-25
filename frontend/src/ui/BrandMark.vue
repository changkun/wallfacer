<script setup lang="ts">
// The mark of Wallfacer: a person on a wall that is being built. It has colors of
// its own that no palette changes, and is drawn in brand.svg, from which the icon of
// the app is made too. Pressed, the wall goes, and as it is laid again its first row
// lifts the person back up. No working screen shows it.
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
.mark :deep(.person) {
  transition: translate var(--dur-hover);
}
.mark:not(.mark--runs):hover :deep(.person) {
  translate: 0 -2px;
}
/* A brick leaves to its own side, and in the order of the drawing: from the ground up. */
.mark :deep(.wall rect) {
  --x: -1px;
}
.mark :deep(.wall rect:nth-child(2)) {
  --x: 1px;
}
.mark--runs :deep(.wall rect) {
  animation: lay-again 1s both;
}
.mark--runs :deep(.wall rect:nth-child(3)) { animation-delay: 0.16s; }
.mark--runs :deep(.wall rect:nth-child(4)) { animation-delay: 0.32s; }
.mark--runs :deep(.person) {
  animation: rise-with-wall 1.4s;
}
</style>
