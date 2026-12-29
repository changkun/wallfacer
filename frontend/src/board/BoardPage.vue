<script setup lang="ts">
// The board, and the open task on top, which can be one of the team that is not on this
// computer.
import { computed, onUnmounted, toRef, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import ProjectInBar from '../projects/ProjectInBar.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import NewTaskDialog from '../task/NewTaskDialog.vue';
import TaskDialog from '../task/open/TaskDialog.vue';
import { useTeamStore } from '../team/team';
import TeamOffer from '../team/TeamOffer.vue';
import TeamStanding from '../team/TeamStanding.vue';
import TeamTask from '../team/TeamTask.vue';
import { reason } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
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
const dialog = useDialogStore();
const team = useTeamStore();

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

// The open task is in the address, so that it can be linked to and the back
// button closes it.
const text = (value: unknown) => (typeof value === 'string' ? value : '');
const openId = computed(() => text(route.query.task));
const openTask = computed(() => (openId.value ? tasks.find(openId.value) : null));
/** What else the address names. */
const others = computed(() => {
  const { task: _task, tab: _tab, team: _team, ...rest } = route.query;
  return rest;
});
function close() {
  void router.replace({ path: route.path, query: others.value });
}
const showTab = (tab: string) => router.replace({ path: route.path, query: { ...route.query, tab } });
watch(openId, async (id) => {
  if (!id) return;
  let problem = 'This task is not in this workspace. It may have been deleted.';
  try {
    // Asked again when the workspace was switched before the answer came.
    while (openId.value === id && tasks.find(id) === undefined) await tasks.load(id);
  } catch (e) {
    problem = reason(e);
  }
  if (openId.value !== id || tasks.find(id)) return;
  close();
  await dialog.alert(problem, 'Task not found');
}, { immediate: true });
// A task of the team that is on this computer opens with all that is known of it here,
// also when it has come only now, because the person has taken it.
const openTeamId = computed(() => text(route.query.team));
watch(() => openTeamId.value && tasks.tasks.find((t) => t.shared?.id === openTeamId.value && !t.shared.left)?.id, (here) => {
  if (here) void router.replace({ path: route.path, query: { ...others.value, task: here } });
}, { immediate: true });

// A notice about the hooks of a repository leads to where they are read.
watch([() => text(route.query.hooks), () => workspace.id], ([folder, id]) => {
  if (!folder || !id) return;
  ui.openHooks(id, folder);
  const { hooks: _hooks, ...rest } = route.query;
  void router.replace({ path: route.path, query: rest });
}, { immediate: true });

// Deleted, or left behind in another workspace, while it was open.
watch(openTask, (task, before) => { if (!task && before && before.id === openId.value) close(); });
</script>

<template>
  <InBar place="tools"><BoardActions /></InBar>
  <main class="board-host">
    <ProjectInBar class="board-host__project" />
    <div v-if="!tasks.loaded || tasks.error" class="board-host__state"><LoadState :of="list" failed="The tasks could not be loaded."><template #default /></LoadState></div>
    <template v-if="tasks.loaded">
      <TeamStanding />
      <UnreadTasks />
      <div v-if="isEmpty && !workspace.state?.workspace.team_board" class="board-host__offer"><TeamOffer /></div>
      <BoardTasks />
    </template>
  </main>

  <TaskDialog v-if="openTask" :key="openTask.id" :task="openTask" :tab="text(route.query.tab)" @update:tab="showTab" @close="close" />
  <TeamTask v-if="openTeamId && team.board" :id="openTeamId" :key="openTeamId" :board="team.board" @close="close" />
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
}
.board-host__state {
  padding: var(--sp-4) var(--sp-5) 0;
}
.board-host__offer:not(:empty) {
  padding: var(--sp-3) var(--sp-5) 0;
}
.board-host__project {
  padding: var(--sp-3) var(--sp-4) 0;
}
</style>
