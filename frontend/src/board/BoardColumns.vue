<script setup lang="ts">
// The tasks in columns side by side. On a phone they are the parts of one page, see useFolding:
// what waits and what is at work as cards, and the rest with one line for each.
import { computed, ref } from 'vue';
import { useUiStore } from '../stores/ui';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight } from '../ui/bar';
import { hint } from '../ui/shortcuts';
import ArchivedTasks from './ArchivedTasks.vue';
import { useBoardStore } from './board';
import BoardCards from './BoardCards.vue';
import BoardColumn from './BoardColumn.vue';
import BoardFrame from './BoardFrame.vue';
import { useFolding } from './folding';
import GroupControls from './GroupControls.vue';
import type { Group } from './grouping';
import NewTaskButton from './NewTaskButton.vue';
import type { Parts } from './parts';
import { spentOn } from './spent';

const props = defineProps<{ parts: Parts }>();
const board = useBoardStore();
const ui = useUiStore();
const { groups, group } = props.parts.grouping;
const { dragged } = props.parts.dropping;

// The ID of a group is its own only among those of the same kind.
const { onPhone, columns, turn } = useFolding('wallfacer-board-folded', () => groups.value, (id) => `${group.value}/${id}`);
const order = computed(() => columns.value.map((g) => g.shown.map((c) => c.id).join()).join('|'));
const archiveAsked = ref(false);
function openArchive(id: string) {
  archiveAsked.value = true;
  turn(id);
}
const isStatus = (g: Group, id: string) => group.value === 'status' && g.id === id;
/** Where no column has them, what is over is below all. */
const hasDone = computed(() => columns.value.some((g) => isStatus(g, 'done')));

const frame = ref<InstanceType<typeof BoardFrame> | null>(null);
const parts = { ...props.parts, placed: () => frame.value?.placed() };
</script>

<template>
  <BoardFrame ref="frame" :columns="columns" :order="order" :empty="onPhone && !board.filtered ? t('No tasks yet') : ''">
    <BoardColumn v-for="g in columns" :key="g.id" :of="g" :filtered="board.filtered" :folded="g.folded" :can-fold="g.canFold" :is-part="onPhone" :spent="spentOn(g.shown)" @fold="turn(g.id)">
      <template v-if="!onPhone" #controls><GroupControls v-if="group === 'status'" :of="g" /></template>
      <template v-if="isStatus(g, 'backlog') && !barIsTight" #top>
        <NewTaskButton :title="t('New task ({0})', hint('newTask'))" @press="ui.newTask = true" />
      </template>
      <BoardCards
        class="cards" :class="{ 'cards--closed': onPhone || isStatus(g, 'done') }" :cards="g.shown" :head="g" :parts="parts"
        :row="onPhone && (g.id === 'backlog' || g.id === 'done')"
      />
      <template #strip>
        <!-- It lies over the strip only while a card is dragged, so that the strip can be pressed. -->
        <BoardCards class="cards cards--over" :class="{ 'cards--ready': dragged }" :cards="[]" :head="g" :parts="parts" />
        <button v-if="isStatus(g, 'backlog')" type="button" class="icon-btn strip-button" aria-label="New task" :title="t('New task ({0})', hint('newTask'))" @click="ui.newTask = true"><AppIcon name="add" /></button>
        <button v-if="isStatus(g, 'done')" type="button" class="icon-btn strip-button" aria-label="Archived tasks" title="Archived tasks" @click="openArchive(g.id)"><AppIcon name="archive" /></button>
      </template>
      <template v-if="isStatus(g, 'done')" #bottom><ArchivedTasks :opened="archiveAsked" :row="onPhone"><GroupControls v-if="onPhone" :of="g" /></ArchivedTasks></template>
    </BoardColumn>
    <ArchivedTasks v-if="onPhone && !hasDone" row />
  </BoardFrame>
  <ArchivedTasks v-if="!onPhone && !hasDone" class="over" row />
</template>

<style scoped>
/* All that is left of the column takes a dropped card. */
.cards {
  flex: 1 0 auto;
  min-height: 48px;
}
/* What comes next follows the last card. No task is dropped into what is done. */
.cards--closed {
  flex: none;
  min-height: 0;
}
.over {
  flex: none;
  max-height: 50%;
  padding: 0 var(--sp-4) calc(8px + var(--foot-room));
  overflow-y: auto;
}
.cards--over {
  position: absolute;
  inset: 0;
  pointer-events: none;
}
.cards--ready {
  z-index: 1;
  pointer-events: auto;
}
.strip-button {
  flex: none;
  margin: 6px 0;
}
</style>
