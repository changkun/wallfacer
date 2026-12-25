<script setup lang="ts">
// The board, with the files of the workspace beside it and the open task on
// top. An open file takes the board's place under a tab of its own.
import { computed, markRaw, onMounted, onUnmounted, ref, toRef, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { BOARD_TAB_ID, useEditorTabsStore } from '../files/editorTabs';
import EditorTabStrip from '../files/EditorTabStrip.vue';
import ExplorerPanel from '../files/ExplorerPanel.vue';
import FileEditor from '../files/FileEditor.vue';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import NewTaskDialog from '../task/NewTaskDialog.vue';
import TaskDialog from '../task/open/TaskDialog.vue';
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
function close() {
  const { task: _task, tab: _tab, ...rest } = route.query;
  void router.replace({ path: route.path, query: rest });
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
          <EmptyBoard v-if="isEmpty && !dismissed" @dismiss="dismiss" />
          <BoardColumns v-else />
        </template>
      </main>
      <FileEditor v-for="tab in files.tabs" v-show="files.activeId === tab.path" :key="tab.path" :path="tab.path" />
    </div>
  </div>

  <TaskDialog v-if="openTask" :key="openTask.id" :task="openTask" :tab="text(route.query.tab)" @update:tab="showTab" @close="close" />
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
@media (max-width: 720px) {
  .explorer-panel + .board-page__main {
    display: none;
  }
}
</style>
