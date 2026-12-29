<script setup lang="ts">
// The columns of the board divided once more, across: a row for each project, tag, person or
// model. The heads of the columns stay in sight.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import GroupHead from '../ui/GroupHead.vue';
import { useTurned } from '../ui/groups';
import ArchivedTasks from './ArchivedTasks.vue';
import { useBoardStore } from './board';
import BoardCards from './BoardCards.vue';
import GroupControls from './GroupControls.vue';
import type { Group } from './grouping';
import type { Parts } from './parts';
import { spentOn } from './spent';

const props = defineProps<{ parts: Parts }>();
const board = useBoardStore();
const { groups, group, lanes, groupsOf } = props.parts.grouping;

const { turned: closed, turn } = useTurned();
/** Of a row, the cards of each column. A row does not have the columns that are empty in it. */
const cellsOf = (lane: Group) => {
  const cells = new Map(groupsOf(group.value, lane).map((g) => [g.id, g]));
  return groups.value.map((g) => cells.get(g.id) ?? { ...g, all: [], shown: [] });
};
const widths = computed(() => `repeat(${groups.value.length}, minmax(220px, 1fr))`);
</script>

<template>
  <div class="lanes" :style="{ '--columns': widths }">
    <div class="lanes__heads frost">
      <div v-for="g in groups" :key="g.id" class="lanes__head"><GroupHead :of="g" :filtered="board.filtered" :spent="spentOn(g.shown)" /><span class="lanes__controls"><GroupControls :of="g" /></span></div>
    </div>
    <section v-for="lane in lanes" :key="lane.id" class="lane" :aria-label="lane.name">
      <button type="button" class="lane__head" :aria-expanded="!closed.has(lane.id)" @click="turn(lane.id)">
        <AppIcon :name="closed.has(lane.id) ? 'chevron-right' : 'chevron-down'" :size="13" /><GroupHead :of="lane" :filtered="board.filtered" :spent="spentOn(lane.shown)" />
      </button>
      <div v-if="!closed.has(lane.id)" class="lane__cells">
        <div v-for="g in cellsOf(lane)" :key="g.id" class="lane__cell" data-board-column role="group" :aria-label="g.name"><BoardCards class="lane__cards" :cards="g.shown" :head="g" :lane="lane" :parts="parts" /></div>
      </div>
    </section>
    <ArchivedTasks class="lanes__over" row />
  </div>
</template>

<style scoped>
.lanes {
  flex: 1;
  min-height: 0;
  padding: 0 var(--sp-4) calc(var(--sp-5) + var(--foot-room));
  overflow: auto;
}
.lanes__heads,
.lane__cells {
  display: grid;
  grid-template-columns: var(--columns);
  gap: 14px;
}
.lanes__heads {
  --frost-on: var(--bg);
  position: sticky;
  top: 0;
  z-index: 2;
  width: fit-content;
  min-width: 100%;
  padding: 4px 0;
}
.lanes__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  height: 32px;
  padding: 0 2px 0 17px; /* the mark stands over those of the cards */
}
.lanes__controls {
  margin-left: auto;
  white-space: nowrap;
}
.lanes__over {
  margin-top: 12px;
}
.lane + .lane {
  margin-top: 12px;
}
.lane__head {
  position: sticky;
  left: 0;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: max(32px, var(--touch));
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
.lane__head:hover {
  background: var(--bg-hover);
}
.lane__cell {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 4px;
  border-radius: var(--r-xl);
}
.lane__cards {
  flex: 1;
  min-height: 40px;
}
</style>
