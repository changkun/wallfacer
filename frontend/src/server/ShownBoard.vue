<script setup lang="ts">
// What the members of an organization work on. Everybody shows the workspaces that they
// chose to, and only their computers know how these stand: without one there is no word
// of a person's work, which the board says.
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import BoardColumn from '../board/BoardColumn.vue';
import BoardFrame from '../board/BoardFrame.vue';
import { COLUMN_OF, COLUMNS, type Column, type ColumnId } from '../board/columns';
import { instant } from '../lib/format';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import ShownCard from './ShownCard.vue';
import { useShownBoard } from './shownBoard';
import type { ShownTask } from './shownTask';
import ShownTaskDialog from './ShownTaskDialog.vue';

const props = defineProps<{ org: string; organization: string }>();
const route = useRoute();
const router = useRouter();
const team = useShownBoard(props.org);
const command = `wallfacer auth login --server ${window.location.origin}`;

const byName = (a: { name: string }, b: { name: string }) => a.name.localeCompare(b.name);
const people = computed(() => [...team.data.value?.people ?? []].sort(byName));
// A workspace can come a moment before the news of the member who shows it.
const persons = computed(() => new Map(people.value.map((p) => [p.id, p])));
const workspaces = computed(() => (team.data.value?.workspaces ?? []).filter((w) => persons.value.has(w.person)).sort(byName));

const EVERY = '';
const askedPerson = ref(EVERY);
const askedWorkspace = ref(EVERY);
const personChoices = computed(() => [
  { value: EVERY, label: 'Everybody' },
  ...people.value.map((p) => ({ value: p.id, label: p.name, hint: p.connected ? undefined : 'Not connected' })),
]);
const workspaceChoices = computed(() => [
  { value: EVERY, label: 'All workspaces' },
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
const columns = computed(() => {
  const of: Record<ColumnId, ShownTask[]> = { backlog: [], progress: [], waiting: [], done: [] };
  for (const w of workspaces.value) {
    for (const task of w.tasks) of[COLUMN_OF[task.status]].push({ task, workspace: w, person: persons.value.get(w.person)! });
  }
  const passes = (s: ShownTask) => (!person.value || s.person.id === person.value) && (!workspace.value || s.workspace.id === workspace.value);
  return (Object.keys(COLUMNS) as ColumnId[]).map((id) => {
    const all = ORDER[id] ? of[id].sort(ORDER[id]) : of[id];
    return { id, name: COLUMNS[id], column: { all, shown: all.filter(passes) } satisfies Column<ShownTask> };
  });
});
const order = computed(() => columns.value.map(({ column }) => column.shown.map((s) => s.task.id).join()).join('|'));
const EMPTY: Record<ColumnId, string> = {
  backlog: 'Nothing is planned.', progress: 'No agent is working.', waiting: 'Nothing waits for anybody.', done: 'Nothing has landed in the last seven days.',
};

// The open task is in the address, which can be sent to somebody.
const openId = computed(() => (typeof route.query.task === 'string' ? route.query.task : ''));
const openTask = computed(() => columns.value.flatMap(({ column }) => column.all).find((s) => s.task.id === openId.value));
const close = () => router.replace({ query: {} });

/** As many names as fit beside the choices. */
const NAMED = 3;
const away = computed(() => {
  const names = people.value.filter((p) => !p.connected).map((p) => p.name);
  const more = names.length - NAMED;
  // One more would take the place of its name.
  return more > 1 ? `${names.slice(0, NAMED).join(', ')} and ${more} others` : names.join(', ');
});
</script>

<template>
  <LoadState :of="team" failed="The board could not be loaded.">
    <div v-if="!workspaces.length" class="team-none">
      <p>{{ people.some((p) => p.connected) ? 'There is no workspace here that you can see.' : 'No computer of a member is connected.' }}</p>
      <p class="team-none__how">
        The board shows live what the members work on, to those who can read the code. Connect your computer with <code>{{ command }}</code>:
        you see the workspaces whose repositories you have in yours. To add one, switch on “Show it to {{ organization }}” in its settings.
      </p>
    </div>
    <div v-else class="team">
      <div class="team__bar">
        <AppSelect v-model="askedPerson" :options="personChoices" aria-label="Whose tasks" small />
        <AppSelect v-model="askedWorkspace" :options="workspaceChoices" aria-label="Workspace" small />
        <span v-if="away" class="team__away" title="What they work on is not here, because no computer of theirs is connected">Not connected: {{ away }}</span>
      </div>
      <BoardFrame class="team__board" :order="order">
        <BoardColumn v-for="{ id, name, column } in columns" :id="id" :key="id" :name="name" :column="column" :filtered="!!person || !!workspace" :empty="EMPTY[id]">
          <ShownCard v-for="s in column.shown" :key="s.task.id" :of="s" />
        </BoardColumn>
      </BoardFrame>
    </div>
    <ShownTaskDialog v-if="openId" :id="openId" :key="openId" :shown="openTask" :org="org" :organization="organization" :people="persons" @close="close" />
  </LoadState>
</template>

<style scoped>
.team {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.team__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 14px;
  /* The words of the choices begin where the title does. */
  margin-left: -9px;
}
.team__away {
  margin-left: auto;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
@media (max-width: 720px) {
  .team__away {
    margin-left: 9px;
  }
}
.team-none {
  max-width: 620px;
  line-height: 1.5;
}
.team-none > p {
  margin: 0 0 8px;
}
.team-none__how {
  color: var(--ink-3);
  overflow-wrap: anywhere;
}
</style>
