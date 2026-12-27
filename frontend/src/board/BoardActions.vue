<script setup lang="ts">
// The board's own controls in the top bar: the filter, the files, the
// automation and the trash.
import AppIcon from '../ui/AppIcon.vue';
import { hint } from '../ui/shortcuts';
import { useUiStore } from '../stores/ui';
import AppSelect from '../ui/AppSelect.vue';
import AutomationMenu from './AutomationMenu.vue';
import { useBoardStore } from './board';
import SearchBar from './SearchBar.vue';

const ui = useUiStore();
const board = useBoardStore();
</script>

<template>
  <AppSelect v-if="board.people.length" v-model="board.whose" :options="board.people" aria-label="Whose tasks" small />
  <SearchBar />
  <button
    type="button" class="icon-btn" :class="{ on: ui.showExplorer }" :aria-pressed="ui.showExplorer"
    aria-label="Files" :title="`Files (${hint('explorer')})`" @click="ui.showExplorer = !ui.showExplorer"
  ><AppIcon name="folder" /></button>
  <AutomationMenu />
  <button type="button" class="icon-btn" title="Trash" aria-label="Trash" @click="ui.showTrash = true"><AppIcon name="trash" /></button>
</template>
