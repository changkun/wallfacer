<script setup lang="ts">
// The cards of one group, as cards or as the lines of a list. A card is dragged inside the
// backlog to change its place, and into another group where that means something.
import { computed, nextTick } from 'vue';
import draggable from 'vuedraggable';
import TeamCard from '../team/TeamCard.vue';
import { useTeamStore } from '../team/team';
import type { Head } from '../ui/groups';
import { matches } from '../ui/shortcuts';
import { useBoardStore } from './board';
import type { Parts } from './parts';
import type { Placed } from './placed';
import RoutineCard from './RoutineCard.vue';
import TaskCard from './TaskCard.vue';

const props = defineProps<{
  cards: Placed[];
  head: Head;
  /** The group of the other kind that they are in as well, on a board with lanes. */
  lane?: Head;
  parts: Parts;
  row?: boolean;
}>();

const board = useBoardStore();
const team = useTeamStore();
const { headOf, group, lanesBy } = props.parts.grouping;
const { dragged, into } = props.parts.dropping;

/** What a drop here does, or undefined where the card cannot be dropped. */
function dropOf(card: Placed): (() => unknown)[] | undefined {
  const places = [{ by: group.value, head: props.head }, ...props.lane ? [{ by: lanesBy.value, head: props.lane }] : []];
  const does = places.filter(({ by, head }) => headOf(by, card).id !== head.id).map(({ by, head }) => into(by, head, card));
  return does.length && !does.includes(undefined) ? does as (() => unknown)[] : undefined;
}
const takes = () => !!dragged.value && !!dropOf(dragged.value);

const byStatus = computed(() => group.value === 'status');
const inOrder = computed(() => byStatus.value && props.head.id === 'backlog' && !props.lane && board.view.order === 'hand');
/** No task goes from here by hand, and none comes. */
const fixed = computed(() => byStatus.value && !props.lane && !['backlog', 'progress'].includes(props.head.id));

interface Moved { moved?: { element: Placed; newIndex: number }; added?: { element: Placed } }
// A card that goes to another group stays where it was until the server has moved it.
function onChange({ moved, added }: Moved) {
  if (added) dropOf(added.element)?.forEach((act) => act());
  if (!moved) return;
  const shown = props.cards.filter((t) => t.id !== moved.element.id);
  shown.splice(moved.newIndex, 0, moved.element);
  props.parts.placed();
  void board.drop(moved.element, shown);
}
async function onKeydown(e: KeyboardEvent) {
  const by = !inOrder.value ? 0 : matches('cardUp', e) ? -1 : matches('cardDown', e) ? 1 : 0;
  const links = [...(e.currentTarget as Element).querySelectorAll<HTMLElement>('[data-card-link]')];
  const at = links.indexOf(e.target as HTMLElement);
  if (!by || at < 0) return;
  e.preventDefault();
  void board.move(props.cards[at].id, by);
  // An element that is put elsewhere loses the focus.
  await nextTick();
  links[at].focus();
}
</script>

<template>
  <draggable
    :model-value="cards" :group="{ name: 'board', pull: true, put: takes }" item-key="id" class="board-cards" :class="{ 'board-cards--rows': row }" :animation="150"
    :disabled="fixed" :sort="inOrder" filter="button, input" :prevent-on-filter="false" :delay="150" :delay-on-touch-only="true" ghost-class="board-cards__ghost"
    @start="dragged = cards[$event.oldIndex]" @end="dragged = undefined" @change="onChange" @keydown="onKeydown"
  >
    <template #item="{ element }">
      <TeamCard v-if="element.team" :board="team.board!" :task="element.team" :row="row" :in-column="byStatus" :tells="board.tells" :tells-tag="board.tellsTag" />
      <RoutineCard v-else-if="element.task.kind === 'routine'" :task="element.task" :row="row" :in-column="byStatus" />
      <TaskCard v-else :task="element.task" :row="row" :in-column="byStatus" v-bind="parts.factsOf(element.id)" />
    </template>
  </draggable>
</template>

<style scoped>
.board-cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.board-cards--rows {
  gap: 0;
}
.board-cards__ghost {
  opacity: 0.45;
}
/* The titles begin below each other, also of what has no ▷. */
@media (max-width: 768px) {
  .board-cards--rows:has(.task-card__step--icon) :deep(.task-card__steps:not(:has(> .task-card__step--icon))) {
    display: inline-flex;
    width: calc(var(--touch) - 8px);
    visibility: hidden;
  }
}
</style>
