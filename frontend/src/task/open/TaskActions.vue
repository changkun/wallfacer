<script setup lang="ts">
// What can be done with an open task, in the bar over it. The frequent ones are words there and the
// main one is dark. A tight bar has all in its one menu, and only the main one is a button, on a
// phone at the foot. The head of a panel has one button, and the rest in a menu beside it.
import { computed } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { ReviewMethod } from '../../api/types.gen';
import { t } from '../../i18n';
import AppIcon from '../../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../../ui/AppMenu.vue';
import AtFoot from '../../ui/AtFoot.vue';
import { barIsTight } from '../../ui/bar';
import BarMenu from '../../ui/BarMenu.vue';
import { RARE, useTaskActions, type TaskAction } from '../actions';
import { useOpenPull } from './openPull';
import { useReplyStore } from './reply';

const props = defineProps<{ task: TaskRecord; /** They are in the head of a panel, and not in the bar. */ inPanel?: boolean }>();

const actions = useTaskActions();
const main = computed(() => actions.main(props.task));
const offered = computed(() => actions.offered(props.task));
/** To resume what is paused, and to merge once more what was stopped, has its button beside the reason, among what is open. */
const isBelow = (a: TaskAction) => (a === 'resume' ? !!actions.pauseOf(props.task) : a === 'done' && !!props.task.landing?.stop);
/** An agent that has ended its turn goes on with what is written to it; without a word it seldom has something to do. */
const isRare = (a: TaskAction) => RARE.has(a) || (a === 'resume' && props.task.status === 'waiting' && offered.value[0] !== a);
const frequent = computed(() => offered.value.filter((a) => a !== main.value && !isRare(a) && !isBelow(a)));
// Alone, they need no menu, unless it is what ends the work for good.
const buttons = computed(() => {
  if (offered.value[0] === 'stop-part') return [];
  if (props.inPanel) return main.value ? [] : (frequent.value.length ? frequent.value : offered.value).slice(0, 1);
  return barIsTight.value ? [] : main.value || frequent.value.length ? frequent.value : offered.value;
});
const named = (id: TaskAction) => ({ id, ...actions.named(props.task, id) });
// While something is written, Send is what the screen is for.
const replies = useReplyStore();
const first = computed(() => main.value && named(main.value));

const { entry: pull } = useOpenPull(() => props.task);
type Entry = TaskAction | 'pull' | `review ${ReviewMethod}`;
const menu = computed((): MenuItem<Entry>[] => {
  const left = actions.menu(props.task, offered.value.filter((a) => a !== main.value && !buttons.value.includes(a)));
  const reviews = actions.otherReviews(props.task).map(({ id, label, hint }) => ({ id: `review ${id}` as const, label: t('Review · {0}', label), icon: 'review' as const, hint }));
  const items: MenuItem<Entry>[] = left.flatMap((item): MenuItem<Entry>[] => (item.id === 'review' ? [{ ...item, hint: actions.reviewHint(props.task) }, ...reviews] : [item]));
  // Beside the other ways in which the work can land, and before what discards it.
  const at = items.findIndex((item) => item.danger);
  return pull.value ? items.toSpliced(at < 0 ? items.length : at, 0, pull.value) : items;
});
function choose(id: Entry) {
  if (id === 'pull') void pull.value?.run();
  else if (id.startsWith('review ')) void actions.run(props.task, 'review', { review: id.slice('review '.length) as ReviewMethod });
  else void actions.run(props.task, id as TaskAction);
}
</script>

<template>
  <section v-if="offered.length" class="actions" aria-label="Actions">
    <span v-for="{ id, label, title, danger } in buttons.map(named)" :key="id" class="actions__one">
      <button type="button" class="btn quiet" :class="{ danger }" :title="title" :disabled="actions.busy(task)" @click="actions.run(task, id)">{{ label }}</button>
      <AppMenu
        v-if="id === 'review'" :items="actions.otherReviews(task)" label="Review method" icon="chevron-down" button-class="icon-btn sm"
        :disabled="actions.busy(task)" @select="actions.run(task, 'review', { review: $event })"
      />
    </span>
    <BarMenu v-if="menu.length && !inPanel" :items="menu" label="More actions" button-class="icon-btn" :disabled="actions.busy(task)" @select="choose" />
    <AtFoot v-if="first" as="step">
      <button type="button" class="btn actions__main" :class="{ ghost: replies.isBegun(task.id), merges: first.merges }" :title="first.title" :disabled="actions.busy(task)" @click="actions.run(task, first.id)">
        <AppIcon :name="first.icon" :size="13" /> {{ first.label }}
      </button>
    </AtFoot>
    <!-- In a panel each button has the same place, before the menu. -->
    <AppMenu v-if="menu.length && inPanel" :items="menu" label="More actions" button-class="icon-btn" :disabled="actions.busy(task)" @select="choose" />
  </section>
</template>

<style scoped>
.actions,
.actions__one {
  display: flex;
  flex: none;
  align-items: center;
}
.actions {
  gap: 2px;
}
.actions .actions__main {
  margin-left: 6px;
}
</style>
