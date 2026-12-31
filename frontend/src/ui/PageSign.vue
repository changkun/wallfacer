<script setup lang="ts">
// The number, the dot or the mark at an entry of the navigation. The name of the entry has it in words.
import type { PageSign } from './pageSign';
import StateGlyph from './StateGlyph.vue';

defineProps<{ sign: PageSign }>();
</script>

<template>
  <span v-if="sign.runs" class="page-sign page-sign--runs" :title="sign.text" aria-hidden="true"><StateGlyph glyph="run" label="" /></span>
  <span
    v-else class="page-sign" :class="sign.count ? ['page-sign--count', { 'page-sign--many': sign.count >= 100 }] : ['page-sign--dot', { 'page-sign--waits': sign.waits }]"
    :title="sign.text" aria-hidden="true"
  >{{ sign.count }}</span>
</template>

<style scoped>
.page-sign {
  flex: none;
}
.page-sign--count {
  min-width: 18px;
  box-sizing: border-box;
  padding: 0 5px;
  border-radius: var(--r-sm);
  background: var(--gold);
  color: var(--gold-fg);
  font-size: var(--fs-xs);
  font-weight: var(--fw-medium);
  font-variant-numeric: tabular-nums;
  line-height: 18px;
  text-align: center;
}
/* The middle of a dot and of a mark is that of a number. */
.page-sign--dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
  margin-right: 5.5px;
}
.page-sign--waits {
  background: var(--gold);
}
.page-sign--runs {
  display: grid;
  margin-right: 1px;
}
</style>
