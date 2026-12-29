<script setup lang="ts">
// The board's own controls in the top bar: the filter, the automation, the trash and how the
// tasks are shown. The backlog has the button for a new task; a view without a backlog has it here.
import AppIcon from '../ui/AppIcon.vue';
import { useUiStore } from '../stores/ui';
import AppSelect from '../ui/AppSelect.vue';
import DisplayMenu from '../ui/DisplayMenu.vue';
import { hint } from '../ui/shortcuts';
import AutomationMenu from './AutomationMenu.vue';
import { useBoardStore } from './board';
import { useGrouping } from './grouping';
import SearchBar from './SearchBar.vue';
import { ORDERS, PROPERTIES } from './view';

const ui = useUiStore();
const board = useBoardStore();
const { choices, group } = useGrouping();
</script>

<template>
  <AppSelect v-if="board.people.length" v-model="board.whose" :options="board.people" aria-label="Whose tasks" small />
  <SearchBar class="board-search topbar__yields" />
  <DisplayMenu
    :view="board.view" :changed="board.viewChanged" :groups="choices" :orders="ORDERS" :properties="PROPERTIES" finished="Finished tasks"
    @change="board.change" @reset="board.resetView"
  />
  <AutomationMenu />
  <button type="button" class="icon-btn" title="Trash" aria-label="Trash" @click="ui.showTrash = true"><AppIcon name="trash" /></button>
  <button v-if="group !== 'status' || (board.view.layout === 'board' && board.view.rows !== 'none')" type="button" class="icon-btn" :title="`New task (${hint('newTask')})`" aria-label="New task" @click="ui.newTask = true"><AppIcon name="add" /></button>
</template>

<style scoped>
.board-search {
  width: 280px;
}
</style>
