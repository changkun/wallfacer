<script setup lang="ts">
// The state of a task, a spec, a check or a run as a brick of the wall that the logo is: its
// place is dashed before it is begun, it fills from the left while somebody works on it, hangs
// over its place while it waits for the person, is whole when it is done, and breaks when it
// fails. The shape says the state as well as the color. Its name is spoken and is its tooltip;
// where the word stands beside it, an empty name makes it decoration.
import { computed, useId } from 'vue';
import { GLYPH, type Glyph } from '../lib/labels';

const props = withDefaults(defineProps<{
  glyph: Glyph;
  /** In place of the usual word for it. */
  label?: string;
  /** How far the brick of "part" is filled, from 0 to 1. */
  share?: number;
  /** The height of the icons that it stands among. The brick is wider and a little lower. */
  size?: number;
  /** Does not move, where it names a state and shows nobody at work. */
  still?: boolean;
}>(), { label: undefined, share: 0.5, size: 16 });

const name = computed(() => props.label ?? GLYPH[props.glyph]);
const WHOLE = 24;
const id = useId();
const filled = computed(() => (props.glyph === 'run' ? WHOLE : WHOLE * Math.min(1, Math.max(0, props.share))));
</script>

<template>
  <svg
    class="glyph" :class="[`glyph--${glyph}`, { 'glyph--still': still }]" :width="(size * 26) / 16" :height="(size * 14) / 16" viewBox="0 0 26 14" fill="none"
    :role="name ? 'img' : undefined" :aria-label="name || undefined" :aria-hidden="!name || undefined"
  >
    <title v-if="name">{{ name }}</title>
    <rect v-if="glyph === 'todo'" class="glyph__place" x="1" y="1" width="24" height="12" rx="4" />
    <rect v-else-if="glyph === 'ready'" x="1" y="1" width="24" height="12" rx="4" />
    <template v-else-if="glyph === 'part' || glyph === 'run'">
      <clipPath :id="id"><rect x="1" y="1" width="24" height="12" rx="4" /></clipPath>
      <g :clip-path="`url(#${id})`"><rect class="glyph__fill" x="1" y="1" :width="filled" height="12" /></g>
      <rect x="1" y="1" width="24" height="12" rx="4" />
    </template>
    <template v-else-if="glyph === 'wait'">
      <rect class="glyph__brick" x="1" width="24" height="9.5" rx="3.5" />
      <path class="glyph__ground" d="M3.5 13h19" />
    </template>
    <rect v-else-if="glyph === 'done'" class="glyph__brick" width="26" height="14" rx="4.5" />
    <path v-else-if="glyph === 'failed'" class="glyph__brick" d="M4.5 0h7.7l-2 4.7 3.3 2.8-2.7 6.5H4.5A4.5 4.5 0 0 1 0 9.5v-5A4.5 4.5 0 0 1 4.5 0zM14.8 0h6.7A4.5 4.5 0 0 1 26 4.5v5a4.5 4.5 0 0 1-4.5 4.5h-7.9l2.7-7.3-3.3-2.8z" />
    <template v-else>
      <rect x="1" y="1" width="24" height="12" rx="4" />
      <path d="M7 7h12" />
    </template>
  </svg>
</template>

<style scoped>
.glyph {
  flex: none;
  color: var(--ink-4);
  stroke: currentColor;
  stroke-width: 1.6;
}
.glyph--ready {
  color: var(--ink-3);
}
.glyph--part,
.glyph--run {
  color: var(--run);
}
.glyph--wait {
  color: var(--warn);
}
.glyph--done {
  color: var(--ok);
}
.glyph--failed {
  color: var(--err);
}
.glyph__place {
  stroke-dasharray: 3.2 2.6;
}
.glyph__brick,
.glyph__fill {
  fill: currentColor;
  stroke: none;
}
.glyph__ground {
  stroke: var(--ink-4);
  stroke-width: 1.6;
  stroke-linecap: round;
}
.glyph--cancelled {
  stroke-linecap: round;
}
.glyph--run .glyph__fill {
  transform: translateX(-10px);
  animation: lay 2.4s ease-in-out infinite;
}
.glyph--still .glyph__fill {
  animation: none;
}
</style>
