<script setup lang="ts">
// The tasks in columns side by side. A phone shows one at a time, and has the rows of a board that
// is divided once more as parts of each column.
import { computed, ref } from 'vue';
import { useUiStore } from '../stores/ui';
import AppIcon from '../ui/AppIcon.vue';
import GroupHead from '../ui/GroupHead.vue';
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
import type { Parts } from './parts';
import { spentOn } from './spent';

const props = defineProps<{ parts: Parts }>();
const board = useBoardStore();
const ui = useUiStore();
const { groups, group, rows, groupsOf } = props.parts.grouping;
const { dragged } = props.parts.dropping;

const { canFold, isFolded, turn } = useFolding('wallfacer-board-folded');
/** The ID of a group is its own only among those of the same kind. */
const keyOf = (id: string) => `${group.value}/${id}`;
const columns = computed(() => groups.value.map((g) => ({ ...g, folded: isFolded(keyOf(g.id)) })));
const order = computed(() => groups.value.map((g) => g.shown.map((c) => c.id).join()).join('|'));
const archiveAsked = ref(false);
function openArchive(id: string) {
  archiveAsked.value = true;
  turn(keyOf(id));
}
const partsOf = (g: Group) => (rows.value === 'none' ? [] : groupsOf(rows.value, g).filter((part) => part.all.length));
const isStatus = (g: Group, id: string) => group.value === 'status' && g.id === id;
/** Where no column has them, what is over is below all. */
const hasDone = computed(() => groups.value.some((g) => isStatus(g, 'done')));

const frame = ref<InstanceType<typeof BoardFrame> | null>(null);
const parts = { ...props.parts, placed: () => frame.value?.placed() };
</script>

<template>
  <BoardFrame ref="frame" :columns="columns" :order="order">
    <BoardColumn v-for="g in columns" :key="g.id" :of="g" :filtered="board.filtered" :folded="g.folded" :can-fold="canFold" :spent="spentOn(g.shown)" @fold="turn(keyOf(g.id))">
      <template #controls><GroupControls :of="g" /></template>
      <template v-if="isStatus(g, 'backlog') && !barIsTight" #top>
        <button type="button" class="new-task" aria-label="New task" :title="`New task (${hint('newTask')})`" @click="ui.newTask = true"><AppIcon name="add" :size="14" /> New</button>
      </template>
      <section v-for="part in partsOf(g)" :key="part.id" class="part" :aria-label="part.name">
        <div class="part__head"><GroupHead :of="part" :filtered="board.filtered" :spent="spentOn(part.shown)" /></div>
        <BoardCards :cards="part.shown" :head="g" :lane="part" :parts="parts" />
      </section>
      <BoardCards v-if="!partsOf(g).length" class="cards" :class="{ 'cards--closed': isStatus(g, 'done') }" :cards="g.shown" :head="g" :parts="parts" />
      <template #strip>
        <!-- It lies over the strip only while a card is dragged, so that the strip can be pressed. -->
        <BoardCards class="cards cards--over" :class="{ 'cards--ready': dragged }" :cards="[]" :head="g" :parts="parts" />
        <button v-if="isStatus(g, 'backlog')" type="button" class="icon-btn strip-button" aria-label="New task" :title="`New task (${hint('newTask')})`" @click="ui.newTask = true"><AppIcon name="add" /></button>
        <button v-if="isStatus(g, 'done')" type="button" class="icon-btn strip-button" aria-label="Archived tasks" title="Archived tasks" @click="openArchive(g.id)"><AppIcon name="archive" /></button>
      </template>
      <template v-if="isStatus(g, 'done')" #bottom><ArchivedTasks :opened="archiveAsked" /></template>
    </BoardColumn>
  </BoardFrame>
  <ArchivedTasks v-if="!hasDone" class="over" row />
</template>

<style scoped>
/* All that is left of the column takes a dropped card. */
.cards {
  flex: 1 0 auto;
  min-height: 48px;
}
/* No task is dropped there, and what is over follows the last card. */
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
.part + .part {
  margin-top: 8px;
}
.part__head {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding-left: 13px; /* the mark stands over those of the cards */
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
.new-task {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 36px;
  border: 1px dashed var(--rule-2);
  border-radius: var(--r-lg);
  background: none;
  font: inherit;
  font-size: var(--fs-base);
  color: var(--ink-3);
  cursor: pointer;
  transition:
    color var(--dur-hover),
    border-color var(--dur-hover);
}
.new-task:hover {
  border-color: var(--ink-4);
  color: var(--ink);
}
.strip-button {
  flex: none;
  margin: 6px 0;
}
</style>
