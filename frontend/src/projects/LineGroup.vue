<script setup lang="ts" generic="T extends Line">
// A group in the work or the plan of a project: a line for each thing, with its state, its name and
// at its end the one thing to know of it, or the slot. The whole line is pressed. Of a long group
// the first are there, and the others after a press.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import type { Glyph } from '../lib/labels';
import ListHead from '../ui/ListHead.vue';
import LiveWords from '../ui/LiveWords.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import type { Line } from './work';

/** One more than this is there too: a line that says so would take its place. */
const MOST = 6;

const props = defineProps<{ name: string; glyph: Glyph; share?: number; lines: T[]; /** What there is to know of all, such as their repository. */ note?: string; /** There are more than the page has. */ more?: boolean }>();
const all = ref(false);
const isLong = computed(() => props.lines.length > MOST + 1);
const shown = computed(() => (isLong.value && !all.value ? props.lines.slice(0, MOST) : props.lines));
</script>

<template>
  <section :aria-label="note ? `${name}, ${note}` : name">
    <ListHead class="line-head" :name="name" :count="more ? `${lines.length}+` : lines.length" :note="note">
      <StateGlyph :glyph="glyph" :share="share" label="" />
      <template v-if="$slots.head" #end><slot name="head" /></template>
    </ListHead>
    <ul class="list-rows">
      <li v-for="line in shown" :key="line.id" class="list-row line">
        <StateGlyph :glyph="line.glyph" :share="share" :label="line.state" />
        <RouterLink class="list-row__name line__name" :to="line.to" :title="[line.name, line.title].filter(Boolean).join('\n')" @click="line.before?.()">{{ line.name }}</RouterLink>
        <slot name="end" :line="line"><span v-if="line.doing" class="line__beside line__doing"><LiveWords :text="line.doing.text" :end="line.doing.end" /><span class="line__lasts">{{ ` · ${line.beside}` }}</span></span><span v-else-if="line.beside" class="line__beside" :class="line.tone && `line__beside--${line.tone}`">{{ line.beside }}</span></slot>
      </li>
      <li v-if="isLong && !all"><button type="button" class="list-row line__more" @click="all = true">{{ lines.length - MOST }} more</button></li>
    </ul>
  </section>
</template>

<style scoped>
.line-head {
  gap: 9px;
  min-height: var(--h-control);
}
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
/* As wide whatever it says, so that the name before it stays as it is. */
.line__doing {
  --words: var(--ink-3);
  flex: 0 0 50%;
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
.line__more {
  padding-left: calc(var(--row-reach) + 25px);
  border: none;
  background: none;
  color: var(--ink-3);
  font: inherit;
}
</style>
