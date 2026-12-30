<script setup lang="ts">
// All tasks of a team's board in their columns, for a page without a computer of its own.
// The backlog is put into order by hand, for everybody. It has the button for a new task, but on a
// phone, where the page has that.
import { computed, ref, watch } from 'vue';
import draggable from 'vuedraggable';
import type { BoardTask } from '../api/types';
import BoardColumn from '../board/BoardColumn.vue';
import BoardFrame from '../board/BoardFrame.vue';
import { COLUMN_OF, COLUMNS, orderAfter, statusHead, type ColumnId } from '../board/columns';
import { useFolding } from '../board/folding';
import NewTaskButton from '../board/NewTaskButton.vue';
import { t } from '../i18n';
import { instant } from '../lib/format';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { EVERYBODY, isOf, type TeamBoard } from './board';
import TeamCard from './TeamCard.vue';

const props = defineProps<{ board: TeamBoard; whose: string }>();
const emit = defineEmits<{ write: [] }>();

const lastFirst = (a: BoardTask, b: BoardTask) => instant(b.since) - instant(a.since);
const ORDER: Record<ColumnId, (a: BoardTask, b: BoardTask) => number> = {
  backlog: (a, b) => a.position - b.position, progress: lastFirst, waiting: (a, b) => lastFirst(b, a), done: lastFirst,
};
// The new order shows at once. What the server says next takes its place.
const placed = ref<string[]>();
watch(() => props.board.view, () => { placed.value = undefined; });

const byState = computed(() => (Object.keys(COLUMNS) as ColumnId[]).map((id) => {
  const all = props.board.view.tasks.filter((t) => COLUMN_OF[t.status] === id).sort(ORDER[id]);
  const { value: order } = placed;
  if (id === 'backlog' && order) all.sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id));
  return { ...statusHead(id), all, shown: all.filter((t) => isOf(t, props.whose)) };
}));
const { onPhone, columns, turn } = useFolding('wallfacer-team-folded', () => byState.value);
const nobody = computed(() => (!onPhone.value ? '' : props.whose === EVERYBODY ? t('No tasks yet') : t('No matching tasks')));
const order = computed(() => columns.value.map((c) => c.shown.map((t) => t.id).join()).join('|'));

const moving = useAction(async (task: BoardTask, after: string) => {
  try {
    await props.board.ask.move(task.id, after);
  } catch (e) {
    placed.value = undefined;
    throw e;
  }
}, { failed: t('The task was not moved.'), key: (task) => task.id });

const frame = ref<InstanceType<typeof BoardFrame> | null>(null);
function reorder({ moved }: { moved?: { element: BoardTask; newIndex: number } }) {
  if (!moved) return;
  const { id } = moved.element;
  const backlog = byState.value.find((c) => c.id === 'backlog')!;
  const order = orderAfter(backlog.all.map((t) => t.id), backlog.shown.map((t) => t.id).filter((other) => other !== id).toSpliced(moved.newIndex, 0, id), id);
  placed.value = order;
  frame.value?.placed();
  void moving.run(moved.element, order[order.indexOf(id) - 1] ?? '');
}
</script>

<template>
  <BoardFrame ref="frame" :columns="columns" :order="order" :empty="nobody">
    <BoardColumn v-for="c in columns" :key="c.id" :of="c" :filtered="whose !== EVERYBODY" :folded="c.folded" :can-fold="c.canFold" :is-part="onPhone" @fold="turn(c.id)">
      <template v-if="c.id === 'backlog' && !onPhone" #top><NewTaskButton @press="emit('write')" /></template>
      <template v-if="c.id === 'backlog'" #strip>
        <button type="button" class="icon-btn" aria-label="New task" title="New task" @click="emit('write')"><AppIcon name="add" /></button>
      </template>
      <draggable
        v-if="c.id === 'backlog' && c.shown.length" :model-value="c.shown" item-key="id" class="team-columns__list" :class="{ 'team-columns__list--rows': onPhone }" :animation="150" filter="button, a[target]" :prevent-on-filter="false"
        :delay="150" :delay-on-touch-only="true" ghost-class="team-columns__ghost" @change="reorder"
      >
        <template #item="{ element }"><TeamCard :board="board" :task="element" :row="onPhone" in-column /></template>
      </draggable>
      <template v-else-if="c.id !== 'backlog'">
        <TeamCard v-for="t in c.shown" :key="t.id" :board="board" :task="t" :row="onPhone && c.id === 'done'" in-column />
      </template>
    </BoardColumn>
  </BoardFrame>
</template>

<style scoped>
.team-columns__list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.team-columns__list--rows {
  gap: 0;
}
.team-columns__ghost {
  opacity: 0.45;
}
</style>
