<script setup lang="ts">
// The states as columns, with a lane across them for each project, tag, person or model. The heads
// of the columns stay in sight.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { panelRoom } from '../ui/asidePane';
import GroupHead from '../ui/GroupHead.vue';
import { useTurned } from '../ui/groups';
import ArchivedTasks from './ArchivedTasks.vue';
import { useBoardStore } from './board';
import BoardCards from './BoardCards.vue';
import GroupControls from './GroupControls.vue';
import type { Parts } from './parts';
import { spentOn } from './spent';

const props = defineProps<{ parts: Parts }>();
const board = useBoardStore();
const { groups, lanes, groupsOf } = props.parts.grouping;

const { turned: closed, turn } = useTurned();
/** As in BoardFrame, a panel over the board leaves them as wide as they are. */
const widths = computed(() => {
  const n = groups.value.length;
  return `repeat(${n}, ${panelRoom.value ? `max(220px, (100cqw - ${n + 1} * var(--sp-3)) / ${n})` : 'minmax(220px, 1fr)'})`;
});
</script>

<template>
  <div class="lanes" :style="{ '--columns': widths }">
    <div class="lanes__heads cover">
      <div v-for="g in groups" :key="g.id" class="lanes__head"><GroupHead :of="g" :filtered="board.filtered" :spent="spentOn(g.shown)" /><span class="lanes__controls"><GroupControls :of="g" /></span></div>
    </div>
    <section v-for="lane in lanes" :key="lane.id" class="lane" :aria-label="lane.name">
      <button type="button" class="lane__head" :aria-expanded="!closed.has(lane.id)" @click="turn(lane.id)">
        <AppIcon :name="closed.has(lane.id) ? 'chevron-right' : 'chevron-down'" :size="13" /><GroupHead :of="lane" :filtered="board.filtered" :spent="spentOn(lane.shown)" />
      </button>
      <div v-if="!closed.has(lane.id)" class="lane__cells">
        <div v-for="g in groupsOf('status', lane)" :key="g.id" class="lane__cell" data-board-column role="group" :aria-label="g.name"><BoardCards class="lane__cards" :cards="g.shown" :head="g" :lane="lane" :parts="parts" /></div>
      </div>
    </section>
    <ArchivedTasks class="lanes__over" row />
  </div>
</template>

<style scoped>
.lanes {
  flex: 1;
  min-height: 0;
  padding: 0 var(--sp-3) calc(var(--sp-3) + var(--foot-room));
  padding-right: calc(var(--sp-3) + var(--panel-room, 0px));
  overflow: auto;
  scroll-padding-inline: var(--sp-3) calc(var(--sp-3) + var(--panel-room, 0px));
}
.lanes__heads,
.lane__cells {
  display: grid;
  grid-template-columns: var(--columns);
  gap: var(--sp-3);
}
.lanes__heads {
  --cover: var(--bg);
  position: sticky;
  top: 0;
  z-index: 2;
  width: fit-content;
  min-width: 100%;
  padding: 4px;
}
.lanes__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  height: 32px;
  padding: 0 4px 0 9px; /* the mark stands above those of the lanes */
}
.lanes__controls {
  margin-left: auto;
  white-space: nowrap;
}
.lanes__over {
  margin-top: 12px;
}
/* As wide as its cells, so that the room at the end of the page comes after them. Its ground is
   that of a column. */
.lane {
  width: fit-content;
  min-width: 100%;
  padding: 7px 4px 4px;
  border-radius: var(--r-xl);
  background: var(--bg-sunk);
}
.lane + .lane {
  margin-top: var(--sp-3);
}
.lane__head {
  position: sticky;
  left: 8px; /* counted from inside the padding of the page */
  display: flex;
  align-items: center;
  gap: 8px;
  height: max(26px, var(--touch));
  margin: 0 4px 2px;
  padding: 0 5px; /* its mark is as far from the side of the lane as from its top */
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
