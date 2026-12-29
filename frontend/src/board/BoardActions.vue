<script setup lang="ts">
// The board's own controls in the top bar: the filter, the automation and the trash.
import AppIcon from '../ui/AppIcon.vue';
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
  <SearchBar class="board-search topbar__yields" />
  <AutomationMenu />
  <button type="button" class="icon-btn" title="Trash" aria-label="Trash" @click="ui.showTrash = true"><AppIcon name="trash" /></button>
</template>

<style scoped>
.board-search {
  width: 280px;
}
</style>
