<script setup lang="ts">
// The board, with the files of the workspace beside it and the open task on
// top, which can be one of the team that is not on this computer. An open file takes the
// board's place under a tab of its own.
import { computed, markRaw, onMounted, onUnmounted, ref, toRef, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useFileComments } from '../comments/fileComments';
import { BOARD_TAB_ID, useEditorTabsStore } from '../files/editorTabs';
import EditorTabStrip from '../files/EditorTabStrip.vue';
import ExplorerPanel from '../files/ExplorerPanel.vue';
import FileEditor from '../files/FileEditor.vue';
import ProjectMenu from '../projects/ProjectMenu.vue';
import { useProjectsStore } from '../projects/projects';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import NewTaskDialog from '../task/NewTaskDialog.vue';
import TaskDialog from '../task/open/TaskDialog.vue';
import { useTeamStore } from '../team/team';
import TeamStanding from '../team/TeamStanding.vue';
import TeamTask from '../team/TeamTask.vue';
import { reason } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import { useBoardStore } from './board';
import BoardActions from './BoardActions.vue';
import BoardColumns from './BoardColumns.vue';
import EmptyBoard from './EmptyBoard.vue';
import TrashDialog from './TrashDialog.vue';

const route = useRoute();
const router = useRouter();
const tasks = useTaskStore();
const board = useBoardStore();
const ui = useUiStore();
const dialog = useDialogStore();
const files = useEditorTabsStore();
const team = useTeamStore();
const projects = useProjectsStore();
useFileComments(() => ui.showExplorer || files.tabs.length > 0);

const controls = markRaw(BoardActions);
onMounted(() => { ui.setTopbarActions(controls); void files.restore(); });
onUnmounted(() => {
  ui.clearTopbarActions(controls);
  // The Back button leaves the page with a dialog open, which must not come back with it.
  ui.newTask = false;
  ui.showTrash = false;
});
// A new task is written on the board, not beside an open file.
watch(() => ui.newTask, (on) => { if (on) files.activeId = BOARD_TAB_ID; }, { immediate: true });

const list = {
  data: computed({ get: () => (tasks.loaded ? tasks.tasks : undefined), set: () => {} }),
  error: toRef(tasks, 'error'),
  loading: computed({ get: () => !tasks.loaded && !tasks.error, set: () => {} }),
  reload: tasks.refresh,
};

const DISMISSED_KEY = 'wallfacer-empty-composer-dismissed';
const dismissed = ref(readDismissed());
function readDismissed(): boolean {
  try { return sessionStorage.getItem(DISMISSED_KEY) === '1'; } catch { return false; }
}
function dismiss() {
  dismissed.value = true;
  try { sessionStorage.setItem(DISMISSED_KEY, '1'); } catch { /* Then it is shown again after a reload. */ }
}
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
  let problem = 'There is no such task in this workspace. It may have been deleted, or it belongs to another one.';
  try {
    // Asked again when the workspace was switched before the answer came.
    while (openId.value === id && tasks.find(id) === undefined) await tasks.load(id);
  } catch (e) {
    problem = reason(e);
  }
  if (openId.value !== id || tasks.find(id)) return;
  close();
  await dialog.alert(problem, 'The task cannot be opened');
}, { immediate: true });
// A task of the team that is on this computer opens with all that is known of it here,
// also when it has come only now, because the person has taken it.
const openTeamId = computed(() => text(route.query.team));
watch(() => openTeamId.value && tasks.tasks.find((t) => t.shared?.id === openTeamId.value && !t.shared.left)?.id, (here) => {
  if (here) void router.replace({ path: route.path, query: { ...others.value, task: here } });
}, { immediate: true });

// Deleted, or left behind in another workspace, while it was open.
watch(openTask, (task, before) => { if (!task && before && before.id === openId.value) close(); });
</script>

<template>
  <div class="board-page">
    <ExplorerPanel v-if="ui.showExplorer" @close="ui.showExplorer = false" />
    <div class="board-page__main">
      <EditorTabStrip />
      <!-- Kept in place while a file is on top, so that nothing on it is lost. -->
      <main v-show="files.activeId === BOARD_TAB_ID" class="board-host">
        <div v-if="!tasks.loaded || tasks.error" class="board-host__state"><LoadState :of="list" failed="The tasks could not be loaded."><template #default /></LoadState></div>
        <template v-if="tasks.loaded">
          <!-- In a narrow window the controls of the board take the place of the bar where it is otherwise. -->
          <div v-if="projects.several" class="board-host__project"><ProjectMenu /></div>
          <TeamStanding />
          <EmptyBoard v-if="isEmpty && !dismissed" @dismiss="dismiss" />
          <BoardColumns v-else />
        </template>
      </main>
      <FileEditor v-for="tab in files.tabs" v-show="files.activeId === tab.path" :key="tab.path" :path="tab.path" />
    </div>
  </div>

  <TaskDialog v-if="openTask" :key="openTask.id" :task="openTask" :tab="text(route.query.tab)" @update:tab="showTab" @close="close" />
  <TeamTask v-if="openTeamId && team.board" :id="openTeamId" :key="openTeamId" :board="team.board" @close="close" />
  <NewTaskDialog :open="ui.newTask" @close="ui.newTask = false" />
  <TrashDialog :open="ui.showTrash" @close="ui.showTrash = false" />
</template>

<style scoped>
.board-page {
  flex: 1;
  min-height: 0;
  display: flex;
}
.board-page__main {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.board-host {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.board-host__state {
  padding: var(--sp-4) var(--sp-5) 0;
}
.board-host__project {
  display: none;
}
@media (max-width: 860px) {
  .board-host__project {
    display: block;
    flex: none;
    padding: var(--sp-3) var(--sp-4) 0;
  }
}
@media (max-width: 720px) {
  .explorer-panel + .board-page__main {
    display: none;
  }
}
</style>
