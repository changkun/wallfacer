<script setup lang="ts">
// One thing that the search has found. The row that is selected shows the menu with what else can
// be done; on a tablet, which has no pointer to select a row with, every row does.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import MarkedText from '../ui/MarkedText.vue';
import MarkTile from '../ui/MarkTile.vue';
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
  <div class="list-row palette-row" role="row" :aria-selected="selected" @click="emit('run', row)">
    <span class="palette-icon"><StateGlyph v-if="row.state" :glyph="row.state" :away="row.away" /><MarkTile v-else-if="row.mark" v-bind="row.mark" :size="16" /><AppIcon v-else :name="row.icon" /></span>
    <div class="palette-text" role="gridcell" :title="whole">
      <span class="palette-title"><MarkedText :text="row.title" :words="words" /></span>
      <span v-if="row.context" class="palette-context">{{ row.context }}</span>
      <span v-if="row.snippet" class="palette-snippet" :title="row.snippet"><MarkedText :text="row.snippet" :words="words" /></span>
    </div>
    <span v-if="row.keys" class="palette-keys" aria-hidden="true"><kbd v-for="k in row.keys" :key="k" class="key">{{ k }}</kbd></span>
    <div v-if="row.more?.length && !bare" class="palette-tools" role="gridcell">
      <AppMenu
        v-model:open="menuOpen" :items="row.more" :label="t('More for “{0}”', row.title)"
        button-class="icon-btn sm palette-more" @select="choose"
      />
    </div>
  </div>
</template>

<style scoped>
.palette-row {
  cursor: pointer;
}
.palette-row + .palette-row {
  margin-top: 2px;
}
.palette-icon {
  display: inline-flex;
  flex: none;
  color: var(--ink-3);
}
.palette-text {
  flex: 1;
  display: flex;
  align-items: baseline;
  gap: 0 var(--gap-inline);
  min-width: 0;
}
/* A text gives way to the name and to what is known of the thing, a long path to the name. */
.palette-title,
.palette-context,
.palette-snippet {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.palette-context {
  flex-shrink: 4;
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.palette-snippet {
  flex: 1 1 0;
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
/* On a phone the name has a line to itself. */
@media (max-width: 860px) {
  .palette-row {
    padding-block: 4px;
  }
  .palette-keys {
    display: none;
  }
  .palette-text {
    flex-wrap: wrap;
  }
  .palette-title {
    flex-basis: 100%;
  }
  .palette-context,
  .palette-snippet {
    font-size: var(--fs-sm);
  }
}
</style>
