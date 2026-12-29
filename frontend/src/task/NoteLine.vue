<script setup lang="ts">
// One note on a task. Only what needs the eye has a mark: something at work, something that
// waits, something that went wrong.
import { computed } from 'vue';
import type { Glyph, Tone } from '../lib/labels';
import StateGlyph from '../ui/StateGlyph.vue';

const props = defineProps<{ tone: Tone }>();
const GLYPH_OF: Partial<Record<Tone, Glyph>> = { run: 'run', warn: 'wait', err: 'failed' };
const glyph = computed(() => GLYPH_OF[props.tone]);
</script>

<template>
  <li class="note" :data-tone="tone">
    <StateGlyph v-if="glyph" :glyph="glyph" label="" :size="12" />
    <span class="note__text"><slot /></span>
  </li>
</template>

<style scoped>
.note {
  display: inline-flex;
  align-items: flex-start;
  gap: 5px;
  min-width: 0;
}
.note > svg {
  margin-top: calc((1lh - 12px) / 2);
}
.note__text {
  min-width: 0;
  overflow-wrap: anywhere;
}
</style>
