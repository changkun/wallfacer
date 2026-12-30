<script setup lang="ts">
// The board, and the open task over it. The board stays as it is below, so that the person finds it
// where they left it. A task of the team that is not on this computer is a dialog.
import { computed, onUnmounted, toRef, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import ProjectInBar from '../projects/ProjectInBar.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import NewTaskDialog from '../task/NewTaskDialog.vue';
import { listsWork } from '../task/now';
import OpenTask from '../task/open/OpenTask.vue';
import { useIsBelow } from '../task/open/place';
import { useTeamStore } from '../team/team';
import TeamOffer from '../team/TeamOffer.vue';
import TeamStanding from '../team/TeamStanding.vue';
import TeamTask from '../team/TeamTask.vue';
import InBar from '../ui/InBar.vue';
import LoadState from '../ui/LoadState.vue';
import { useBoardStore } from './board';
import BoardActions from './BoardActions.vue';
import BoardTasks from './BoardTasks.vue';
import TrashDialog from './TrashDialog.vue';
import UnreadTasks from './UnreadTasks.vue';

const route = useRoute();
const router = useRouter();
const tasks = useTaskStore();
const workspace = useOpenWorkspaceStore();
const board = useBoardStore();
const ui = useUiStore();
const team = useTeamStore();
listsWork();

onUnmounted(() => {
  // The Back button leaves the page with a dialog open, which must not come back with it.
  ui.newTask = false;
  ui.showTrash = false;
});

const list = {
  data: computed({ get: () => (tasks.loaded ? tasks.tasks : undefined), set: () => {} }),
  error: toRef(tasks, 'error'),
  loading: computed({ get: () => !tasks.loaded && !tasks.error, set: () => {} }),
  reload: tasks.refresh,
};

const isEmpty = computed(() => Object.values(board.columns).every((c) => !c.all.length));

const isBelow = useIsBelow();

/** What the address names besides what is open. */
const others = computed(() => {
  const { task: _task, tab: _tab, team: _team, ...rest } = route.query;
  return rest;
});
// A task of the team that is on this computer opens with all that is known of it here,
// also when it has come only now, because the person has taken it.
const openTeamId = computed(() => (typeof route.query.team === 'string' ? route.query.team : ''));
watch(() => openTeamId.value && tasks.tasks.find((t) => t.shared?.id === openTeamId.value && !t.shared.left)?.id, (here) => {
  if (here) void router.replace({ path: route.path, query: { ...others.value, task: here } });
}, { immediate: true });
</script>

<template>
  <InBar v-if="!isBelow" place="tools"><BoardActions /></InBar>
  <main class="board-host" :class="{ 'is-below': isBelow }" :inert="isBelow || undefined">
    <ProjectInBar v-if="!isBelow" />
    <div v-if="!tasks.loaded || tasks.error" class="board-host__state"><LoadState :of="list" failed="The tasks could not be loaded."><template #default /></LoadState></div>
    <template v-if="tasks.loaded">
      <TeamStanding />
      <UnreadTasks />
      <div v-if="isEmpty && !workspace.state?.workspace.team_board" class="board-host__offer"><TeamOffer /></div>
      <BoardTasks />
    </template>
  </main>

  <OpenTask />
  <TeamTask v-if="openTeamId && team.board" :id="openTeamId" :key="openTeamId" :board="team.board" @close="router.replace({ path: route.path, query: others })" />
  <NewTaskDialog :open="ui.newTask" @close="ui.newTask = false" />
  <TrashDialog :open="ui.showTrash" @close="ui.showTrash = false" />
</template>

<style scoped>
/* Its columns end with the room for the bar at the foot, below which their cards go on. */
.board-host {
  flex: 1;
  min-width: 0;
  min-height: 0;
  margin-bottom: calc(-1 * var(--foot-room));
  display: flex;
  flex-direction: column;
  container-type: inline-size;
}
.board-host__state {
  padding: var(--sp-4) var(--sp-5) 0;
}
.board-host__offer:not(:empty) {
  padding: var(--sp-3) var(--sp-5) 0;
}
</style>
