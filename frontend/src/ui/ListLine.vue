<script setup lang="ts">
// One line of a list of work, in one shape wherever it is listed: the sign of its state, its name,
// and in grey what there is to know of it now. The whole line is pressed. In a wide window all of it
// is beside each other, and a long name is cut. On a phone the name is whole, on two lines if it needs
// them, and what is grey is on the line below. The slot named end takes a button in place of the grey,
// and the other one the name where that is more than its letters.
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import type { Glyph, Tone } from '../lib/labels';
import LiveWords from './LiveWords.vue';
import StateGlyph from './StateGlyph.vue';

withDefaults(defineProps<{
  name: string;
  to: RouteLocationRaw;
  glyph: Glyph;
  /** In place of the usual word for the glyph. */
  state?: string;
  /** How much of the ring of "part" is closed. */
  share?: number;
  /** The tooltip of all of it. */
  title?: string;
  beside?: string;
  /** What is done now, which stands before that. */
  doing?: string;
  tone?: Tone;
  /** What the link has besides, for the list that it is in. */
  link?: Record<string, unknown>;
  tag?: 'li' | 'article';
}>(), { state: undefined, share: undefined, title: undefined, beside: '', doing: '', tone: undefined, link: undefined, tag: 'li' });
defineEmits<{ open: [] }>();
</script>

<template>
  <component :is="tag" class="list-row line">
    <StateGlyph class="line__sign" :glyph="glyph" :share="share" :label="state" />
    <RouterLink class="list-row__name line__name" :to="to" :title="title" v-bind="link" @click="$emit('open')"><slot>{{ name }}</slot></RouterLink>
    <slot name="end">
      <span v-if="doing" class="line__beside line__doing"><LiveWords :text="doing" /><span v-if="beside" class="line__lasts">{{ ` · ${beside}` }}</span></span>
      <span v-else-if="beside" class="line__beside" :class="tone && `line__beside--${tone}`">{{ beside }}</span>
    </slot>
  </component>
</template>

<style scoped>
.line {
  position: relative;
  gap: 9px;
}
.line:hover {
  background: var(--bg-hover);
}
.line__name {
  flex: 1 1 auto;
  color: var(--ink);
  text-decoration: none;
  outline: none;
}
.line__name::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--r-sm);
}
.line__name:focus-visible::after {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
/* A button at the end is for something else, and its ground lies inside that of the row. */
.line > :slotted(.btn) {
  position: relative;
}
.line > :slotted(.btn.at-end) {
  margin-right: calc(2px - var(--row-reach));
}
.line__beside {
  flex: 0 1 auto;
  min-width: 56px;
  max-width: 55%;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  text-align: right;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* It has the room that the name leaves, whatever it says, so that the name stays as it is. */
.line__name:has(+ .line__doing) {
  flex-grow: 0;
}
.line__doing {
  --words: var(--ink-3);
  flex: 1 1 0;
  min-width: 42%;
  max-width: none;
  display: flex;
  justify-content: flex-end;
}
.line__lasts {
  flex: none;
  white-space: pre;
}
.line__beside--warn {
  color: var(--warn-ink);
}
.line__beside--err {
  color: var(--err-ink);
}
@media (max-width: 768px) {
  .line {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr) auto;
    gap: 0 9px;
    align-content: center;
    min-height: var(--touch);
  }
  /* On the middle of the first line of the name. */
  .line__sign {
    align-self: start;
    margin-top: calc(6px + (1.4em - 16px) / 2);
  }
  .line__name {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    margin-block: 6px;
    line-height: 1.4;
    overflow-wrap: anywhere;
    white-space: normal;
  }
  .line__beside {
    grid-area: 2 / 2 / auto / -1;
    justify-content: flex-start;
    max-width: none;
    margin-block: -6px 6px;
    line-height: 1.4;
    text-align: left;
  }
  /* However much else is known, some words of what is done now are left. */
  .line__lasts {
    max-width: 62%;
    overflow: hidden;
    text-overflow: ellipsis;
  }
}
</style>
