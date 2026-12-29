<script setup lang="ts">
// A page or a panel with nothing on it: a picture, one line and what to do first, which is
// the slot. The pictures are made of the logo's parts, bricks of a wall that is being built
// and the round person on it, in the colors of the theme.
import { useId } from 'vue';

defineProps<{ scene: 'board' | 'agents' | 'notes' | 'shipping'; line: string }>();
const id = useId();
const wall = `url(#${id}-wall)`;
</script>

<template>
  <div class="scene">
    <svg class="scene__picture" viewBox="0 0 240 132" aria-hidden="true">
      <defs>
        <linearGradient :id="`${id}-wall`" gradientUnits="userSpaceOnUse" x1="0" y1="34" x2="0" y2="112">
          <stop v-for="i in 4" :key="i" :class="`scene__wall-${i}`" :offset="(i - 1) / 3" />
        </linearGradient>
      </defs>
      <ellipse v-if="scene !== 'shipping'" class="scene__shade" cx="120" cy="117" rx="98" ry="6" />

      <!-- Three columns of a board, of which each is a wall; the next brick has its place. -->
      <template v-if="scene === 'board'">
        <g :fill="wall">
          <rect x="33" y="97" width="50" height="16" rx="5" />
          <rect x="95" y="97" width="30" height="16" rx="5" /><rect x="129" y="97" width="16" height="16" rx="5" />
          <rect x="95" y="77" width="50" height="16" rx="5" />
          <rect x="157" y="97" width="50" height="16" rx="5" />
          <rect x="157" y="77" width="16" height="16" rx="5" /><rect x="177" y="77" width="30" height="16" rx="5" />
          <rect x="157" y="57" width="50" height="16" rx="5" />
          <rect x="157" y="37" width="30" height="16" rx="5" />
        </g>
        <rect class="scene__next" x="33.75" y="77.75" width="48.5" height="14.5" rx="4.5" />
        <circle cx="120" cy="58" r="15" class="scene__person" />
        <path class="scene__way" d="M62 66c4-20 18-32 36-31M93 30l6 5-5 6" />
      </template>

      <!-- Several at one wall: a brick goes from one to the next. -->
      <template v-else-if="scene === 'agents'">
        <g :fill="wall">
          <rect x="30" y="97" width="38" height="16" rx="5" /><rect x="72" y="97" width="50" height="16" rx="5" /><rect x="126" y="97" width="26" height="16" rx="5" /><rect x="156" y="97" width="54" height="16" rx="5" />
          <rect x="92" y="77" width="42" height="16" rx="5" /><rect x="138" y="77" width="42" height="16" rx="5" /><rect x="184" y="77" width="26" height="16" rx="5" />
          <rect x="164" y="57" width="46" height="16" rx="5" />
          <rect x="67" y="38" width="24" height="13" rx="4.5" transform="rotate(-14 79 44)" />
        </g>
        <circle cx="49" cy="80" r="13" class="scene__person" />
        <circle cx="115" cy="60" r="13" class="scene__second" />
        <circle cx="187" cy="40" r="13" class="scene__sun" />
        <path class="scene__way" d="M50 60c2-6 5-10 10-13M97 42c5 0 9 1 12 3M124 41c10-13 26-19 42-15M160 20l7 6-6 6" />
      </template>

      <!-- A sheet whose lines are bricks, before the day that the person looks at. -->
      <template v-else-if="scene === 'notes'">
        <circle cx="166" cy="46" r="24" class="scene__sun" />
        <rect class="scene__sheet" x="62" y="18" width="92" height="96" rx="10" transform="rotate(-4 108 66)" />
        <g :fill="wall" transform="rotate(-4 108 66)">
          <rect x="76" y="34" width="46" height="11" rx="4" />
          <rect x="76" y="52" width="26" height="11" rx="4" /><rect x="106" y="52" width="34" height="11" rx="4" />
          <rect x="76" y="70" width="40" height="11" rx="4" /><rect x="120" y="70" width="14" height="11" rx="4" />
          <rect x="76" y="88" width="22" height="11" rx="4" />
        </g>
        <g :fill="wall"><rect x="160" y="97" width="44" height="16" rx="5" /></g>
        <circle cx="180" cy="80" r="15" class="scene__person" />
      </template>

      <!-- The wall as the cargo of a boat. -->
      <template v-else>
        <g :fill="wall">
          <rect x="74" y="68" width="40" height="16" rx="5" /><rect x="118" y="68" width="24" height="16" rx="5" />
          <rect x="74" y="48" width="22" height="16" rx="5" /><rect x="100" y="48" width="42" height="16" rx="5" />
          <rect x="74" y="28" width="38" height="16" rx="5" />
        </g>
        <circle cx="163" cy="70" r="14" class="scene__person" />
        <path class="scene__hull" d="M50 88h140c3 0 4.5 2.5 3.5 5-5 12-14 19-28 19H78c-14 0-24-7-30.5-19-1.4-2.6 0-5 2.5-5z" />
        <path class="scene__stripe" d="M58 95h124v3H60z" />
        <path class="scene__sea" d="M24 112c8 0 8-5 16-5s8 5 16 5 8-5 16-5 8 5 16 5 8-5 16-5 8 5 16 5 8-5 16-5 8 5 16 5 8-5 16-5 8 5 16 5 8-5 16-5 8 5 16 5" />
        <path class="scene__sea scene__sea--far" d="M52 122c8 0 8-4 16-4s8 4 16 4 8-4 16-4 8 4 16 4 8-4 16-4 8 4 16 4 8-4 16-4 8 4 16 4" />
      </template>
    </svg>
    <p class="scene__line">{{ line }}</p>
    <div v-if="$slots.default" class="scene__do"><slot /></div>
  </div>
</template>

<style scoped>
.scene {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
}
.scene__picture {
  width: 240px;
  max-width: 100%;
}
/* From the sky to the ground, as in the logo, softened by the surface that they stand on. */
.scene__wall-1 {
  stop-color: color-mix(in oklab, var(--hue-1) 72%, var(--bg-card));
}
.scene__wall-2 {
  stop-color: color-mix(in oklab, color-mix(in oklab, var(--hue-1) 64%, var(--hue-5)) 72%, var(--bg-card));
}
.scene__wall-3 {
  stop-color: color-mix(in oklab, color-mix(in oklab, var(--hue-1) 30%, var(--hue-5)) 72%, var(--bg-card));
}
.scene__wall-4 {
  stop-color: color-mix(in oklab, var(--err) 72%, var(--bg-card));
}
.scene__person {
  fill: var(--hue-1);
}
.scene__second {
  fill: var(--hue-3);
}
.scene__sun {
  fill: var(--warn);
}
.scene__hull {
  fill: color-mix(in oklab, var(--err) 72%, var(--bg-card));
}
.scene__stripe {
  fill: var(--bg-card);
  opacity: 0.35;
}
.scene__shade {
  fill: var(--ink);
  opacity: 0.05;
}
.scene__sheet {
  fill: var(--bg-elevated);
  stroke: var(--rule-2);
}
.scene__next,
.scene__way {
  fill: none;
  stroke: var(--ink-4);
  stroke-width: 1.5;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.scene__next {
  stroke-dasharray: 3 4;
}
.scene__sea {
  fill: none;
  stroke: var(--hue-1);
  stroke-width: 2.5;
  stroke-linecap: round;
}
.scene__sea--far {
  opacity: 0.4;
}
.scene__line {
  margin: 14px 0 0;
  font-size: var(--fs-md);
  color: var(--ink-2);
}
.scene__do {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 14px;
}
</style>
