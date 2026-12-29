<script setup lang="ts">
// Below the title of a spec or a prompt: its state, and what can be done with it.
import type { Glyph } from '../lib/labels';
import StateGlyph from '../ui/StateGlyph.vue';

defineProps<{ glyph: Glyph; share?: number; label: string }>();
</script>

<template>
  <div class="state-line">
    <span class="state-line__state"><StateGlyph :glyph="glyph" :share="share" label="" /> {{ label }}</span>
    <slot />
  </div>
</template>

<style scoped>
.state-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  min-height: var(--h-button);
  color: var(--ink-2);
}
.state-line__state {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ink);
}
</style>
