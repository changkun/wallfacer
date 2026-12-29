<script setup lang="ts">
// The board's own controls in the top bar: the filter, the automation, the trash and how the
// tasks are shown. The backlog has the button for a new task; a view without a backlog has it
// here, and so does a tight bar, whose menu has everything else but the filter.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { useUiStore } from '../stores/ui';
import AppSelect from '../ui/AppSelect.vue';
import { barIsTight, useBarCommands } from '../ui/bar';
import { hint } from '../ui/shortcuts';
import AutomationMenu from './AutomationMenu.vue';
import { useBoardStore } from './board';
import BoardDisplay from './BoardDisplay.vue';
import { useGrouping } from './grouping';
import SearchBar from './SearchBar.vue';

const ui = useUiStore();
const board = useBoardStore();
const { group } = useGrouping();

const hasBacklog = computed(() => group.value === 'status' && (board.view.layout === 'list' || board.view.rows === 'none'));
const newTask = () => { ui.newTask = true; };
const showTrash = () => { ui.showTrash = true; };
useBarCommands(() => [
  { id: 'trash', label: 'Trash', icon: 'trash', run: showTrash },
  ...board.people.map((p, i) => ({ id: `of ${p.value}`, label: p.label, checked: p.value === board.whose, separated: !i, run: () => { board.whose = p.value; } })),
]);
</script>

<template>
  <AppSelect v-if="board.people.length && !barIsTight" v-model="board.whose" :options="board.people" aria-label="Assignee" small />
  <SearchBar class="board-search topbar__yields" />
  <BoardDisplay />
  <AutomationMenu />
  <button v-if="!barIsTight" type="button" class="icon-btn" title="Trash" aria-label="Trash" @click="showTrash"><AppIcon name="trash" /></button>
  <button v-if="barIsTight || !hasBacklog" type="button" class="icon-btn" :title="`New task (${hint('newTask')})`" aria-label="New task" @click="newTask"><AppIcon name="add" /></button>
</template>

<style scoped>
.board-search {
  width: 280px;
}
</style>
