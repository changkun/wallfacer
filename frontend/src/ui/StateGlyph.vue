<script setup lang="ts">
// The state of a task, a spec, a check or a run as a small drawing: its shape says it as well
// as its color. Its name is spoken and is its tooltip. Where the word stands beside it, an
// empty name makes it decoration.
import { computed } from 'vue';
import { GLYPH, GLYPH_COLOR, type Glyph } from '../lib/labels';

const props = withDefaults(defineProps<{
  glyph: Glyph;
  /** In place of the usual word for it. */
  label?: string;
  /** How much of the ring of "part" is closed, from 0 to 1. */
  share?: number;
  size?: number;
  /** In grey, for what is put away. */
  away?: boolean;
  /** Names a state that nothing is in, so nothing turns. */
  still?: boolean;
}>(), { label: undefined, share: 0.5, size: 16 });

const name = computed(() => props.label ?? GLYPH[props.glyph]);
const AROUND = 2 * Math.PI * 6.25;
const closed = computed(() => `${AROUND * Math.min(1, Math.max(0, props.share))} ${AROUND}`);
</script>

<template>
  <svg
    class="glyph" :style="{ color: away ? 'var(--ink-4)' : GLYPH_COLOR[glyph] }" :width="size" :height="size" viewBox="0 0 16 16" fill="none"
    :role="name ? 'img' : undefined" :aria-label="name || undefined" :aria-hidden="!name || undefined"
  >
    <title v-if="name">{{ name }}</title>
    <circle v-if="glyph === 'todo'" class="glyph__dots" cx="8" cy="8" r="6.25" />
    <circle v-else-if="glyph === 'ready'" cx="8" cy="8" r="6.25" />
    <template v-else-if="glyph === 'part'">
      <circle class="glyph__track" cx="8" cy="8" r="6.25" />
      <circle class="glyph__share" cx="8" cy="8" r="6.25" :stroke-dasharray="closed" />
    </template>
    <template v-else-if="glyph === 'run'">
      <circle class="glyph__track" cx="8" cy="8" r="6.25" />
      <path class="glyph__turn" :class="{ 'glyph__turn--still': still }" d="M8 1.75A6.25 6.25 0 0 1 11.125 13.413" />
      <circle class="glyph__core" cx="8" cy="8" r="2.25" />
    </template>
    <template v-else-if="glyph === 'wait'">
      <circle cx="8" cy="8" r="6.25" />
      <path class="glyph__core" d="M8 4a4 4 0 0 1 0 8z" />
    </template>
    <template v-else>
      <circle class="glyph__disc" cx="8" cy="8" r="7" />
      <path v-if="glyph === 'done'" class="glyph__cut" d="M4.9 8.3l2.1 2.1 4.2-4.6" />
      <g v-else-if="glyph === 'merged'" class="glyph__cut glyph__cut--merge">
        <path d="M5.8 4.9v6.2M5.8 5.1c0 2.3 1.6 3.4 4.4 3.4" /><path class="glyph__ends" d="M5.8 4.9h0M5.8 11.1h0M10.3 8.5h0" />
      </g>
      <path v-else-if="glyph === 'failed'" class="glyph__cut" d="M5.6 5.6l4.8 4.8M10.4 5.6l-4.8 4.8" />
      <path v-else class="glyph__cut" d="M5.5 10.5l5-5" />
    </template>
  </svg>
</template>

<style scoped>
.glyph {
  flex: none;
  stroke: currentColor;
  stroke-width: 1.5;
}
/* Twelve dots at equal distances: the ring is 39.27 long. */
.glyph__dots {
  stroke-dasharray: 0 3.2725;
  stroke-linecap: round;
  stroke-width: 1.7;
}
.glyph__track {
  opacity: 0.28;
}
.glyph__share {
  transform: rotate(-90deg);
  transform-origin: center;
}
.glyph__turn {
  stroke-width: 1.8;
  stroke-linecap: round;
  transform-origin: center;
  animation: spin 1.1s linear infinite;
}
.glyph__turn--still {
  animation: none;
}
.glyph__core,
.glyph__disc {
  fill: currentColor;
  stroke: none;
}
.glyph__cut {
  stroke: var(--hue-fg);
  stroke-width: 1.7;
  stroke-linecap: round;
  stroke-linejoin: round;
}
/* Two lines that become one, each with a point at its end. */
.glyph__cut--merge {
  stroke-width: 1;
}
.glyph__ends {
  stroke-width: 2.5;
}
</style>
