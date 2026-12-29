<script setup lang="ts">
// Filters the cards on the board. A text that starts with "@" goes to the
// search over everything instead.
import { ref } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import BarSearch from '../ui/BarSearch.vue';
import { hint, useShortcuts } from '../ui/shortcuts';
import { useUiStore } from '../stores/ui';
import { useBoardStore } from './board';

const board = useBoardStore();
const ui = useUiStore();
const field = ref<HTMLInputElement | null>(null);

function onInput(e: Event) {
  const input = e.target as HTMLInputElement;
  const text = input.value;
  const wanted = text.trim();
  if (wanted.length > 1 && wanted.startsWith('@')) {
    board.filter = '';
    // Vue leaves the field alone when the filter was empty before.
    input.value = '';
    ui.openPaletteWith(wanted.slice(1));
  } else {
    board.filter = text;
  }
}

const bar = ref<InstanceType<typeof BarSearch> | null>(null);
useShortcuts({ filter: () => bar.value?.focus() });
function leave() {
  board.filter = '';
  field.value?.blur();
}
</script>

<template>
  <BarSearch ref="bar" label="Filter tasks" icon="filter" :width="280" :text="board.filter" @clear="board.filter = ''">
    <div class="task-search-wrapper">
      <AppIcon class="task-search-icon" name="filter" :size="14" />
      <input
        ref="field" :value="board.filter" type="text" class="task-search-input" aria-label="Filter tasks"
        placeholder="Filter" :title="`Text or #tag, @ searches everywhere (${hint('filter')})`" autocomplete="off"
        @input="onInput" @keydown.escape.prevent="leave"
      >
      <button v-if="board.filter" type="button" class="task-search-clear" title="Clear filter" aria-label="Clear filter" @click="board.filter = ''; field?.focus()">
        <AppIcon name="close" :size="12" />
      </button>
    </div>
  </BarSearch>
</template>
