<script setup lang="ts">
// The tasks as a list with a head for each group.
import { computed, ref } from 'vue';
import { useUiStore } from '../stores/ui';
import { useTaskActions } from '../task/actions';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight } from '../ui/bar';
import GroupHead from '../ui/GroupHead.vue';
import { useTurned } from '../ui/groups';
import { useGlide } from '../ui/motion';
import { hint } from '../ui/shortcuts';
import ArchivedTasks from './ArchivedTasks.vue';
import { useBoardStore } from './board';
import BoardCards from './BoardCards.vue';
import GroupControls from './GroupControls.vue';
import type { Parts } from './parts';
import { spentOn } from './spent';

const props = defineProps<{ parts: Parts }>();
const board = useBoardStore();
const ui = useUiStore();
const { groups, group } = props.parts.grouping;

const byStatus = computed(() => group.value === 'status');
/** A task is added to the backlog and dropped into what is at work, and the head of Done has what is hidden of it, so these stay with nothing in them. */
const staying = computed(() => (byStatus.value ? ['backlog', 'progress', ...board.hidden ? ['done'] : []] : []));
const shown = computed(() => groups.value.filter((g) => g.all.length || staying.value.includes(g.id)));
const { turned: closed, turn } = useTurned();

const actions = useTaskActions();
/** Named by several words. */
const isLong = (label: string) => label.length > 10;
/** The buttons have one place in all lines, which is as wide as the longest needs. */
const hasLongStep = computed(() => groups.value.some((g) => g.shown.some(({ task }) => {
  const main = task && actions.onCard(task);
  return !!main && isLong(actions.named(task, main).label);
})));

const root = ref<HTMLElement | null>(null);
const glide = useGlide(root, 'task', () => groups.value.map((g) => g.shown.map((c) => c.id).join()).join('|'));
const parts = { ...props.parts, placed: glide.placed };
</script>

<template>
  <div ref="root" class="board-list" :class="{ 'board-list--wide-steps': hasLongStep }" data-board-column>
    <section v-for="g in shown" :key="g.id" class="board-list__group" :class="{ 'board-list__group--headed': group !== 'none' }" :aria-label="g.name">
      <header v-if="group !== 'none'" class="board-list__head cover">
        <button type="button" class="board-list__toggle" :aria-expanded="!closed.has(g.id)" @click="turn(g.id)">
          <AppIcon :name="closed.has(g.id) ? 'chevron-right' : 'chevron-down'" :size="13" /><GroupHead :of="g" :filtered="board.filtered" :spent="spentOn(g.shown)" />
        </button>
        <GroupControls v-if="byStatus" :of="g" />
        <button v-if="byStatus && g.id === 'backlog' && !barIsTight" type="button" class="icon-btn sm" aria-label="New task" :title="t('New task ({0})', hint('newTask'))" @click="ui.newTask = true"><AppIcon name="add" :size="14" /></button>
      </header>
      <BoardCards v-if="!closed.has(g.id)" class="board-list__cards" :cards="g.shown" :head="g" :parts="parts" row />
    </section>
    <ArchivedTasks row />
  </div>
</template>

<style scoped>
.board-list {
  flex: 1;
  min-height: 0;
  padding: 4px calc(var(--sp-5) + var(--panel-room, 0px)) calc(var(--sp-5) + var(--foot-room)) var(--sp-5);
  overflow-y: auto;
  scroll-padding: 44px 0 var(--foot-room);
  container: tasks / inline-size;
}
.board-list__group,
.board-list > :deep(.archived) {
  max-width: 1120px;
  margin: 0 auto 14px;
}
.board-list__head {
  --cover: var(--bg);
  position: sticky;
  top: -4px;
  z-index: 2;
  display: flex;
  align-items: center;
  gap: 4px;
  height: 40px;
  border-bottom: 1px solid var(--rule);
}
.board-list__toggle {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  height: 100%;
  padding: 0 8px;
  border: none;
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
.board-list--wide-steps {
  --steps: 148px;
}
/* The states stand under the mark of their group. */
.board-list__group--headed :deep(.task-card--row) {
  padding-left: 29px;
}
.board-list__cards {
  min-height: 8px;
}
</style>
