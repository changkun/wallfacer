<script setup lang="ts">
// The board's own controls in the top bar: the filter, the automation, the trash and how the
// tasks are shown, which a phone does not let one choose. The backlog has the button for a new task; a view without a backlog has it
// here, and so does a tight bar, whose menu has everything else but the filter. A phone has it
// at its foot.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { useMedia } from '../lib/useSize';
import { useUiStore } from '../stores/ui';
import AppSelect from '../ui/AppSelect.vue';
import { barIsTight, useBarCommands } from '../ui/bar';
import FootButton from '../ui/FootButton.vue';
import { hint } from '../ui/shortcuts';
import AutomationMenu from './AutomationMenu.vue';
import { useBoardStore } from './board';
import BoardViewMenu from './BoardViewMenu.vue';
import { ONE_COLUMN } from './folding';
import { useGrouping } from './grouping';
import SearchBar from './SearchBar.vue';

const ui = useUiStore();
const board = useBoardStore();
const { group, layout } = useGrouping();
const onPhone = useMedia(ONE_COLUMN);

const hasBacklog = computed(() => group.value === 'status' && layout.value !== 'lanes');
const newTask = () => { ui.newTask = true; };
const showTrash = () => { ui.showTrash = true; };
useBarCommands(() => [
  { id: 'trash', label: 'Trash', icon: 'trash', run: showTrash },
  ...board.people.map((p, i) => ({ id: `of ${p.value}`, label: p.label, checked: p.value === board.whose, separated: !i, run: () => { board.whose = p.value; } })),
]);
</script>

<template>
  <AppSelect v-if="board.people.length && !barIsTight" v-model="board.whose" :options="board.people" aria-label="Assignee" small />
  <SearchBar />
  <BoardViewMenu v-if="!onPhone" />
  <AutomationMenu />
  <button v-if="!barIsTight" type="button" class="icon-btn" title="Trash" aria-label="Trash" @click="showTrash"><AppIcon name="trash" /></button>
  <FootButton label="New task" @press="newTask">
    <button v-if="barIsTight || !hasBacklog" type="button" class="icon-btn" :title="`New task (${hint('newTask')})`" aria-label="New task" @click="newTask"><AppIcon name="add" /></button>
  </FootButton>
</template>
