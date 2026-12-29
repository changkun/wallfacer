<script setup lang="ts">
// All tasks of a team's board in their columns, for a page without a computer of its own.
// The backlog is put into order by hand, for everybody.
import { computed, ref, watch } from 'vue';
import draggable from 'vuedraggable';
import type { BoardTask } from '../api/types';
import BoardColumn from '../board/BoardColumn.vue';
import BoardFrame from '../board/BoardFrame.vue';
import { COLUMN_OF, COLUMNS, orderAfter, statusHead, type ColumnId } from '../board/columns';
import { useFolding } from '../board/folding';
import { instant } from '../lib/format';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import EmptyPage from '../ui/EmptyPage.vue';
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

const { canFold, isFolded, turn } = useFolding('wallfacer-team-folded');
const columns = computed(() => (Object.keys(COLUMNS) as ColumnId[]).map((id) => {
  const all = props.board.view.tasks.filter((t) => COLUMN_OF[t.status] === id).sort(ORDER[id]);
  const { value: order } = placed;
  if (id === 'backlog' && order) all.sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id));
  const column = { ...statusHead(id), all, shown: all.filter((t) => isOf(t, props.whose)) };
  return { ...column, folded: isFolded(id) };
}));
const order = computed(() => columns.value.map((c) => c.shown.map((t) => t.id).join()).join('|'));

const moving = useAction(async (task: BoardTask, after: string) => {
  try {
    await props.board.ask.move(task.id, after);
  } catch (e) {
    placed.value = undefined;
    throw e;
  }
}, { failed: 'The task was not moved.', key: (task) => task.id });

const frame = ref<InstanceType<typeof BoardFrame> | null>(null);
function reorder({ moved }: { moved?: { element: BoardTask; newIndex: number } }) {
  if (!moved) return;
  const { id } = moved.element;
  const { all, shown } = columns.value[0];
  const order = orderAfter(all.map((t) => t.id), shown.map((t) => t.id).filter((other) => other !== id).toSpliced(moved.newIndex, 0, id), id);
  placed.value = order;
  frame.value?.placed();
  void moving.run(moved.element, order[order.indexOf(id) - 1] ?? '');
}
</script>

<template>
  <EmptyPage v-if="!board.view.tasks.length" line="No tasks yet"><button type="button" class="btn" aria-label="New task" @click="emit('write')">New</button></EmptyPage>
  <BoardFrame v-else ref="frame" :columns="columns" :order="order">
    <BoardColumn v-for="c in columns" :key="c.id" :of="c" :filtered="whose !== EVERYBODY" :folded="c.folded" :can-fold="canFold" @fold="turn(c.id)">
      <template v-if="c.id === 'backlog'" #top>
        <button type="button" class="btn quiet block" aria-label="New task" @click="emit('write')"><AppIcon name="add" :size="14" /> New</button>
      </template>
      <template v-if="c.id === 'backlog'" #strip>
        <button type="button" class="icon-btn" aria-label="New task" title="New task" @click="emit('write')"><AppIcon name="add" /></button>
      </template>
      <draggable
        v-if="c.id === 'backlog' && c.shown.length" :model-value="c.shown" item-key="id" class="team-columns__list" :animation="150" filter="button, a[target]" :prevent-on-filter="false"
        :delay="150" :delay-on-touch-only="true" ghost-class="team-columns__ghost" @change="reorder"
      >
        <template #item="{ element }"><TeamCard :board="board" :task="element" in-column /></template>
      </draggable>
      <template v-else-if="c.id !== 'backlog'">
        <TeamCard v-for="t in c.shown" :key="t.id" :board="board" :task="t" in-column />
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
.team-columns__ghost {
  opacity: 0.45;
}
</style>
