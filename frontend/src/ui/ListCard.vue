<script setup lang="ts">
// One thing in a list whose rows are cards (`.list-cards`): where it is and since when, its mark
// and its name, why it is there and what belongs to that, and its buttons in the slot. A press
// beside the buttons opens it.
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import type { Tone } from '../lib/labels';

defineProps<{
  name: string;
  /** Without it the card is no link, and says `open`. */
  to?: RouteLocationRaw;
  /** Its page is outside of the console. */
  href?: string;
  why: string;
  /** All of why. */
  title?: string;
  tone?: Tone;
  /** For how long it has been there. It ends the first line, whichever that is. */
  at?: string;
}>();
defineEmits<{ open: [] }>();
</script>

<template>
  <li class="list-card">
    <div v-if="$slots.place" class="list-card__line list-card__place"><slot name="place" /><span class="list-card__at">{{ at }}</span></div>
    <div class="list-card__line">
      <span v-if="$slots.mark" class="list-card__mark"><slot name="mark" /></span>
      <a v-if="href" class="list-card__name" :href="href" target="_blank" rel="noopener">{{ name }}</a>
      <RouterLink v-else-if="to" class="list-card__name" :to="to">{{ name }}</RouterLink>
      <button v-else type="button" class="list-card__name" @click="$emit('open')">{{ name }}</button>
      <span v-if="at && !$slots.place" class="list-card__at">{{ at }}</span>
    </div>
    <p class="list-card__why" :class="tone && `list-card__why--${tone}`" :title="title">{{ why }}</p>
    <div v-if="$slots.below" class="list-card__below"><slot name="below" /></div>
    <div class="list-card__steps"><slot /></div>
  </li>
</template>

<style scoped>
.list-card {
  position: relative;
  padding: 11px 12px 11px 14px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  transition: border-color var(--dur-hover);
}
.list-card:hover {
  border-color: var(--ink-4);
}
.list-card:has(.list-card__name:focus-visible) {
  outline: 2px solid var(--focus-ring);
  outline-offset: 1px;
}
.list-card__line {
  display: flex;
  align-items: baseline;
  gap: 8px;
}
.list-card__place {
  align-items: center;
  margin-bottom: 6px;
}
.list-card__at {
  flex: none;
  margin-left: auto;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.list-card__name {
  min-width: 0;
  padding: 0;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-weight: var(--fw-medium);
  line-height: 1.4;
  text-align: left;
  overflow-wrap: anywhere;
  outline: none;
  cursor: pointer;
}
/* In the middle of the first line of the name, which can have several. */
.list-card__mark {
  display: flex;
  flex: none;
  align-items: center;
  align-self: flex-start;
  height: 1.4em;
}
.list-card__name::after {
  content: "";
  position: absolute;
  inset: 0;
  border-radius: inherit;
}
/* A question can be a page long, and is read where it is answered. */
.list-card__why {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  margin: 2px 0 0;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  line-height: 1.45;
  overflow-wrap: anywhere;
}
.list-card__why--warn {
  color: var(--warn-ink);
}
.list-card__why--err {
  color: var(--err-ink);
}
.list-card__below {
  margin-top: 9px;
}
.list-card__steps {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 9px;
}
.list-card__steps:empty {
  display: none;
}
/* Above the name, whose press covers the card. */
.list-card__steps > :deep(*) {
  position: relative;
}
</style>
