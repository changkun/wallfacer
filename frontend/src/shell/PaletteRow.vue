<script setup lang="ts">
// One thing that the search has found. The row that is selected shows the menu with what else can
// be done; on a tablet, which has no pointer to select a row with, every row does.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import MarkedText from '../ui/MarkedText.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import type { PaletteAction, PaletteRow } from './palette';

const props = defineProps<{
  row: PaletteRow;
  selected: boolean;
  words: string[];
  /** It has no menu: on a phone a press opens the thing, and there is what can be done with it. */
  bare?: boolean;
}>();
const emit = defineEmits<{ run: [PaletteRow | PaletteAction] }>();
const menuOpen = defineModel<boolean>('menuOpen', { default: false });

const whole = computed(() => [props.row.title, props.row.context].filter(Boolean).join(' · '));
const choose = (id: string) => emit('run', props.row.more!.find((m) => m.id === id)!);
</script>

<template>
  <div class="palette-row" role="row" :aria-selected="selected" @click="emit('run', row)">
    <span class="palette-icon"><StateGlyph v-if="row.state" :glyph="row.state" :away="row.away" /><AppIcon v-else :name="row.icon" /></span>
    <div class="palette-text" role="gridcell" :title="whole">
      <div class="palette-line">
        <span class="palette-title"><MarkedText :text="row.title" :words="words" /></span>
        <span v-if="row.context" class="palette-context"><span class="palette-dot">&nbsp;· </span>{{ row.context }}</span>
      </div>
      <div v-if="row.snippet" class="palette-snippet" :title="row.snippet"><MarkedText :text="row.snippet" :words="words" /></div>
    </div>
    <span v-if="row.keys" class="palette-keys" aria-hidden="true"><kbd v-for="k in row.keys" :key="k" class="key">{{ k }}</kbd></span>
    <div v-if="row.more?.length && !bare" class="palette-tools" role="gridcell">
      <AppMenu
        v-model:open="menuOpen" :items="row.more" :label="`More for “${row.title}”`"
        button-class="icon-btn sm palette-more" @select="choose"
      />
    </div>
  </div>
</template>

<style scoped>
.palette-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: max(32px, var(--touch));
  padding: 5px var(--palette-reach);
  border-radius: var(--r-sm);
  cursor: pointer;
}
.palette-row[aria-selected='true'] {
  background: var(--bg-active);
}
.palette-icon {
  display: inline-flex;
  flex: none;
  color: var(--ink-2);
}
.palette-text {
  flex: 1;
  min-width: 0;
}
.palette-line {
  display: flex;
  font-size: var(--fs-base);
  line-height: 18px;
}
.palette-title,
.palette-context,
.palette-snippet {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.palette-title {
  min-width: 0;
}
/* The state of a long name stays in sight; a long path gives way to the name. */
.palette-context {
  flex: none;
  max-width: 50%;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.palette-snippet {
  font-size: var(--fs-sm);
  line-height: 16px;
  color: var(--ink-3);
}
.palette-row[aria-selected='true'] :is(.palette-context, .palette-snippet) {
  color: var(--ink-2);
}
.palette-keys {
  display: flex;
  flex: none;
  gap: 3px;
}
.palette-tools {
  display: none;
  flex: none;
  align-items: center;
  gap: 6px;
}
.palette-row[aria-selected='true'] .palette-tools {
  display: flex;
}
.palette-tools :deep(.palette-more) {
  border-radius: var(--r-xs);
}
.palette-text :deep(mark) {
  color: var(--ink);
}
@media (hover: none) {
  .palette-tools {
    display: flex;
  }
}
@media (max-width: 860px) {
  .palette-keys {
    display: none;
  }
}
/* On a phone the name has the line to itself. */
@media (max-width: 480px) {
  .palette-line {
    flex-direction: column;
  }
  .palette-context {
    max-width: none;
    line-height: 16px;
  }
  .palette-dot {
    display: none;
  }
}
</style>
