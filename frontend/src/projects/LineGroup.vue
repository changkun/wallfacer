<script setup lang="ts" generic="T extends Line">
// A group in the work or the plan of a project: a line for each thing, with the one thing to know of
// it or the slot. Of a long group the first are there, and the others after a press.
import { computed, ref } from 'vue';
import type { Glyph } from '../lib/labels';
import ListHead from '../ui/ListHead.vue';
import ListLine from '../ui/ListLine.vue';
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
      <ListLine
        v-for="line in shown" :key="line.id" :name="line.name" :to="line.to" :glyph="line.glyph" :state="line.state" :share="share" :title="[line.name, line.title].filter(Boolean).join('\n')"
        :doing="line.doing?.text" :beside="line.beside" :tone="line.tone" @open="line.before?.()"
      ><template v-if="$slots.end" #end><slot name="end" :line="line" /></template></ListLine>
      <li v-if="isLong && !all"><button type="button" class="list-row line-more" @click="all = true">{{ lines.length - MOST }} more</button></li>
    </ul>
  </section>
</template>

<style scoped>
.line-head {
  gap: 9px;
  min-height: var(--h-control);
}
.line-more {
  padding-left: calc(var(--row-reach) + 25px);
  border: none;
  background: none;
  color: var(--ink-3);
  font: inherit;
}
</style>
