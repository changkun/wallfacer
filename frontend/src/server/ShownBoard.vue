<script setup lang="ts">
// What members of an organization show of their own boards. Only their computers know how
// these stand: without one there is no word of a person's work, which the board says.
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import BoardColumn from '../board/BoardColumn.vue';
import BoardFrame from '../board/BoardFrame.vue';
import { COLUMN_OF, COLUMNS, statusHead, type ColumnId } from '../board/columns';
import { useFolding } from '../board/folding';
import { t } from '../i18n';
import { instant } from '../lib/format';
import AppSelect from '../ui/AppSelect.vue';
import { barIsTight } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import ShownCard from './ShownCard.vue';
import type { Team } from './shownBoard';
import type { ShownTask } from './shownTask';
import ShownTaskDialog from './ShownTaskDialog.vue';
import { SHOWN } from './shownTask';

const props = defineProps<{ org: string; organization: string; team: Team }>();
const route = useRoute();
const router = useRouter();

const byName = (a: { name: string }, b: { name: string }) => a.name.localeCompare(b.name);
const people = computed(() => [...props.team.people].sort(byName));
// A workspace can come a moment before the news of the member who shows it.
const persons = computed(() => new Map(people.value.map((p) => [p.id, p])));
const workspaces = computed(() => props.team.workspaces.filter((w) => persons.value.has(w.person)).sort(byName));

const EVERY = '';
const askedPerson = ref(EVERY);
const askedWorkspace = ref(EVERY);
const personChoices = computed(() => [
  { value: EVERY, label: t('Everyone') },
  ...people.value.map((p) => ({ value: p.id, label: p.name, hint: p.connected ? undefined : t('Not connected') })),
]);
const workspaceChoices = computed(() => [
  { value: EVERY, label: t('All workspaces') },
  ...workspaces.value.filter((w) => !person.value || w.person === person.value)
    .map((w) => ({ value: w.id, label: w.name, hint: person.value ? undefined : persons.value.get(w.person)!.name })),
]);
// What was chosen can go, and come back.
const among = (choices: { value: string }[], asked: string) => (choices.some((c) => c.value === asked) ? asked : EVERY);
const person = computed(() => among(personChoices.value, askedPerson.value));
const workspace = computed(() => among(workspaceChoices.value, askedWorkspace.value));

const lastFirst = (a: ShownTask, b: ShownTask) => instant(b.task.since) - instant(a.task.since);
const ORDER: Partial<Record<ColumnId, (a: ShownTask, b: ShownTask) => number>> = {
  // The backlog of each stays in the order that its owner gave it.
  progress: lastFirst, waiting: (a, b) => lastFirst(b, a), done: lastFirst,
};
const byState = computed(() => {
  const of: Record<ColumnId, ShownTask[]> = { backlog: [], progress: [], waiting: [], done: [] };
  for (const w of workspaces.value) {
    for (const task of w.tasks) of[COLUMN_OF[task.status]].push({ task, workspace: w, person: persons.value.get(w.person)! });
  }
  const passes = (s: ShownTask) => (!person.value || s.person.id === person.value) && (!workspace.value || s.workspace.id === workspace.value);
  return (Object.keys(COLUMNS) as ColumnId[]).map((id) => {
    const all = ORDER[id] ? of[id].sort(ORDER[id]) : of[id];
    return { ...statusHead(id), all, shown: all.filter(passes) };
  });
});
const { onPhone, columns, turn } = useFolding('wallfacer-members-folded', () => byState.value);
const nobody = computed(() => (!onPhone.value ? '' : person.value || workspace.value ? t('No matching tasks') : t('No tasks yet')));
const order = computed(() => columns.value.map((c) => c.shown.map((s) => s.task.id).join()).join('|'));
// The open task is in the address, which can be sent to somebody.
const openId = computed(() => (typeof route.query.task === 'string' ? route.query.task : ''));
const openTask = computed(() => byState.value.flatMap((c) => c.all).find((s) => s.task.id === openId.value));
const close = () => router.replace({ query: { board: SHOWN } });

/** As many names as fit beside the choices. */
const NAMED = 3;
const away = computed(() => {
  const names = people.value.filter((p) => !p.connected).map((p) => p.name);
  const more = names.length - NAMED;
  // One more would take the place of its name.
  return more > 1 ? t('{0} and {1} others', names.slice(0, NAMED).join(t(', ')), more) : names.join(t(', '));
});
</script>

<template>
  <div class="team">
    <InBar place="tools" :off="barIsTight">
      <div class="team__bar">
        <slot />
        <AppSelect v-model="askedPerson" :options="personChoices" aria-label="Assignee" small />
        <AppSelect v-model="askedWorkspace" :options="workspaceChoices" aria-label="Workspace" small />
      </div>
    </InBar>
    <p v-if="away" class="team__away" title="Their tasks appear when one of their computers is connected">Not connected: {{ away }}</p>
    <BoardFrame :columns="columns" :order="order" :empty="nobody">
      <BoardColumn v-for="c in columns" :key="c.id" :of="c" :filtered="!!person || !!workspace" :folded="c.folded" :can-fold="c.canFold" :is-part="onPhone" @fold="turn(c.id)">
        <ShownCard v-for="s in c.shown" :key="s.task.id" :of="s" :names-workspace="workspaces.length > 1" :row="onPhone && (c.id === 'backlog' || c.id === 'done')" />
      </BoardColumn>
    </BoardFrame>
  </div>
  <ShownTaskDialog v-if="openId" :id="openId" :key="openId" :shown="openTask" :org="org" :organization="organization" :people="persons" @close="close" />
</template>

<style scoped src="./team.css"></style>
<style scoped>
.team__away {
  margin: 0 0 6px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
