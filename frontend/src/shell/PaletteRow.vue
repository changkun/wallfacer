<script setup lang="ts">
// One thing that the search has found. The row that is selected shows the
// button that opens it and the menu with what else can be done; where there is
// no pointer to select a row with, every row shows its menu.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import MarkedText from '../ui/MarkedText.vue';
import type { PaletteAction, PaletteRow } from './palette';

const props = defineProps<{ row: PaletteRow; selected: boolean; words: string[] }>();
const emit = defineEmits<{ run: [PaletteRow | PaletteAction] }>();
const menuOpen = defineModel<boolean>('menuOpen', { default: false });

const whole = computed(() => [props.row.title, props.row.context].filter(Boolean).join(' · '));
const choose = (id: string) => emit('run', props.row.more!.find((m) => m.id === id)!);
</script>

<template>
  <div class="palette-row" role="row" :aria-selected="selected" @click="emit('run', row)">
    <span class="palette-icon" :data-state="row.state"><AppIcon :name="row.icon" /></span>
    <div class="palette-text" role="gridcell" :title="whole">
      <div class="palette-line">
        <span class="palette-title">{{ row.title }}</span>
        <span v-if="row.context" class="palette-context"><span class="palette-dot">&nbsp;· </span>{{ row.context }}</span>
      </div>
      <div v-if="row.snippet" class="palette-snippet" :title="row.snippet"><MarkedText :text="row.snippet" :words="words" /></div>
    </div>
    <span v-if="row.keys" class="palette-keys" aria-hidden="true"><kbd v-for="k in row.keys" :key="k" class="key">{{ k }}</kbd></span>
    <div class="palette-tools" role="gridcell">
      <AppMenu
        v-if="row.more?.length" v-model:open="menuOpen" :items="row.more" :label="`More for “${row.title}”`"
        button-class="icon-btn sm palette-more" @select="choose"
      />
      <button type="button" class="palette-open" :aria-label="`Open “${row.title}”`" title="Open"><AppIcon name="enter" :size="13" /></button>
    </div>
  </div>
</template>

<style scoped>
.palette-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 32px;
  padding: 5px var(--palette-reach);
  border-radius: var(--r-sm);
  cursor: pointer;
}
.palette-row[aria-selected='true'] {
  background: var(--bg-active);
}
.palette-icon {
  position: relative;
  flex: none;
  color: var(--ink-2);
}
.palette-icon[data-state]::after {
  content: '';
  position: absolute;
  top: -3px;
  right: -4px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
}
.palette-icon[data-state='running']::after {
  background: var(--run);
}
.palette-icon[data-state='failed']::after {
  background: var(--err);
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
.palette-open {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border-radius: var(--r-xs);
  background: var(--ink);
  color: var(--bg);
}
.palette-snippet :deep(mark) {
  color: var(--ink);
}
@media (hover: none) {
  .palette-tools {
    display: flex;
  }
  .palette-open {
    display: none;
  }
}
@media (max-width: 860px) {
  .palette-keys,
  .palette-open {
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
