<script setup lang="ts">
// Filters the cards on the board. A text that starts with "@" goes to the search over everything
// instead.
import { computed, nextTick, ref } from 'vue';
import { useUiStore } from '../stores/ui';
import BarSearch from '../ui/BarSearch.vue';
import SearchField from '../ui/SearchField.vue';
import { hint, useShortcuts } from '../ui/shortcuts';
import { useBoardStore } from './board';

const board = useBoardStore();
const ui = useUiStore();

const text = computed({
  get: () => board.filter,
  set: (words) => {
    board.filter = words;
    const wanted = words.trim();
    if (wanted.length < 2 || !wanted.startsWith('@')) return;
    // The field has shown it by then, and is empty when the person comes back.
    void nextTick(() => { board.filter = ''; });
    ui.openPaletteWith(wanted.slice(1));
  },
});

const bar = ref<InstanceType<typeof BarSearch> | null>(null);
useShortcuts({ filter: () => bar.value?.focus() });
</script>

<template>
  <BarSearch ref="bar" label="Filter tasks" icon="filter" :text="board.filter" @clear="board.filter = ''">
    <SearchField v-model="text" label="Filter tasks" placeholder="Filter" icon="filter" :hint="t('Text or #tag, @ searches everywhere ({0})', hint('filter'))" />
  </BarSearch>
</template>
