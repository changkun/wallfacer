<script setup lang="ts">
// The mark of Wallfacer in the colors of the palette: someone who faces a wall.
// Pressed, the dot runs at the wall, bounces off it and comes to rest. No
// working screen shows it.
import { ref } from 'vue';

withDefaults(defineProps<{ size?: number }>(), { size: 16 });

const runs = ref(false);
</script>

<template>
  <button type="button" class="mark" :class="{ 'mark--runs': runs }" aria-label="Play the animation of the logo" @click="runs = true">
    <svg :width="size" :height="size" viewBox="0 0 16 16" aria-hidden="true">
      <circle class="mark__dot" cx="4.3" cy="8" r="3.8" @animationend="runs = false" />
      <rect class="mark__wall" x="10.6" y="0.5" width="4.6" height="15" rx="1.3" />
    </svg>
  </button>
</template>

<style scoped>
.mark {
  display: flex;
  flex: none;
  padding: 0;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  cursor: pointer;
}
.mark > svg {
  overflow: visible;
}
.mark__dot,
.mark__wall {
  transform-box: fill-box;
}
.mark__dot {
  fill: var(--accent);
  /* It is pressed flat where it touches the wall. */
  transform-origin: right center;
  transition: translate var(--dur-hover);
}
.mark__wall {
  fill: var(--ink);
  transform-origin: right bottom;
}
.mark:not(.mark--runs):hover .mark__dot {
  translate: 0.8px;
}
.mark--runs .mark__dot {
  animation: run-at-wall 1.1s;
}
.mark--runs .mark__wall {
  animation: take-hit 1.1s;
}
</style>
