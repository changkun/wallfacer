<script setup lang="ts">
// What is in the menu of workspaces: a field to search or to enter a path, the
// workspaces by whom they belong to, the boards of the team that none of them shows, and the
// folder window where there is one. The field keeps the focus while the arrows move through the rows,
// as in the search of the console.
import { computed, nextTick, onMounted, ref, useId, watch } from 'vue';
import { useRouter } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import MarkTile from '../ui/MarkTile.vue';
import { useAction } from '../ui/action';
import { isComposing } from '../ui/composing';
import { workspaceSettings } from '../lib/links';
import { isPath } from '../lib/paths';
import { shortPath } from '../lib/workspaceName';
import type { TeamBoardHere, Workspace } from '../api/types';
import { useProjectsStore } from '../projects/projects';
import { shortRepository } from '../team/board';
import { useUnopenedBoards } from '../team/openBoard';
import { ONLY_YOU, useOrganizationsStore } from '../stores/organizations';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import WorkspacesProblem from './WorkspacesProblem.vue';
import { useFolderChoice } from './useFolderChoice';
import { useOpenFolder } from './openFolder';

const emit = defineEmits<{ close: [] }>();

const tasks = useTaskStore();
const organizations = useOrganizationsStore();
const projects = useProjectsStore();
const ui = useUiStore();
const router = useRouter();
const workspaces = useWorkspacesStore();

const openFolder = useOpenFolder();
const list = ref<HTMLElement | null>(null);
const id = useId();
const { typed, field, choose, enter, busy, error } = useFolderChoice(async (path) => {
  await openFolder(path);
  emit('close');
}, 'The folder was not opened.');
// The field has to be there first, for a system without a folder window.
onMounted(() => watch(() => ui.folderWanted, (wanted) => {
  if (!wanted) return;
  ui.folderWanted = false;
  void choose();
}, { immediate: true }));

const text = computed(() => typed.value.trim());
const found = computed(() => {
  const wanted = text.value.toLowerCase();
  return workspaces.workspaces.filter((w) =>
    [workspaces.partsOf(w.id).label, ...w.folders, ...w.folders.map(shortPath)].some((t) => t.toLowerCase().includes(wanted)));
});
const ownerOf = (w: Workspace) => organizations.of(w.organization)?.id ?? '';
// As one list while all belong to the same.
const groups = computed(() => {
  if (new Set(workspaces.workspaces.map(ownerOf)).size < 2) return [{ id: '', name: 'Recent', workspaces: found.value }].filter((g) => g.workspaces.length);
  return [...organizations.list, ONLY_YOU]
    .map(({ id: of, name }) => ({ id: of, name, workspaces: found.value.filter((w) => ownerOf(w) === of) }))
    .filter((g) => g.workspaces.length);
});

const { boards: unopened, open: openBoard } = useUnopenedBoards();
const boards = computed(() => {
  const wanted = text.value.toLowerCase();
  return unopened.value.filter((b) => [b.name, ...b.repositories].some((t) => t.toLowerCase().includes(wanted)));
});

/** Its repositories, and whose it is when it could be of several. */
const whereIs = (b: TeamBoardHere) => [organizations.list.length > 1 && organizations.of(b.organization)?.name, b.repositories.map(shortRepository).join(', ')].filter(Boolean).join(' · ');

const PATH = 'path';
const PROJECT = 'project';
const CHOOSE = 'choose';
const rows = computed(() => [...(isPath(text.value) ? [PATH] : []), ...groups.value.flatMap((g) => g.workspaces.map((w) => w.id)), ...boards.value.map((b) => b.id), ...(workspaces.activeId && !text.value ? [PROJECT] : []), ...(workspaces.folderWindow ? [CHOOSE] : [])]);
const selected = ref('');
watch(text, () => { selected.value = ''; });
// Enter must not open anything new when the search has found nothing.
const row = computed(() => rows.value.find((r) => r === selected.value) ?? rows.value.find((r) => r !== PROJECT && r !== CHOOSE));

function run(what: string | undefined) {
  if (what === PATH) void enter();
  else if (what === CHOOSE) void choose();
  else if (what === PROJECT) {
    emit('close');
    projects.editing = {};
  }
  else if (what) {
    const board = boards.value.find((b) => b.id === what);
    if (board) {
      emit('close');
      openBoard(board);
    } else pick(workspaces.workspaces.find((w) => w.id === what)!);
  }
}

const activation = useAction((to: string) => workspaces.activate(to), { failed: 'The workspace was not opened.' });
function pick(w: Workspace) {
  emit('close');
  if (!w.folders.length) return router.push(settingsOf(w.id));
  if (!workspaces.isActive(w.id)) void activation.run(w.id);
}
/** Those of the one on screen follow the tab to the next one, so they name none. */
const settingsOf = (id: string) => workspaceSettings('workspace', workspaces.isActive(id) ? undefined : id);

async function move(step: 1 | -1) {
  const all = rows.value;
  const at = row.value ? all.indexOf(row.value) : step > 0 ? -1 : 0;
  selected.value = all[(at + step + all.length) % all.length];
  await nextTick();
  list.value?.querySelector('[aria-selected="true"]')?.scrollIntoView?.({ block: 'nearest' });
}
function onEnter(e: KeyboardEvent) {
  if (!isComposing(e)) run(row.value);
}

/** The tasks at work and waiting in a workspace, also in one that is not on screen. */
function activity(of: string): string {
  const { counts } = tasks;
  const elsewhere = workspaces.counts.find((c) => c.workspace === of);
  const running = workspaces.isActive(of) ? counts.running : elsewhere?.in_progress ?? 0;
  const waiting = workspaces.isActive(of) ? counts.waiting + counts.failed : elsewhere?.waiting ?? 0;
  return [running && `${running} running`, waiting && `${waiting} waiting`].filter(Boolean).join(', ');
}
</script>

<template>
  <div class="field-wrap">
    <AppIcon name="search" :size="14" />
    <input
      ref="field" v-model="typed" class="field" type="text" role="combobox" aria-expanded="true" :aria-controls="id"
      :aria-activedescendant="row && `${id}-${row}`" :aria-invalid="error !== ''" aria-label="Search or enter a folder path" placeholder="Search or enter a folder path"
      autocomplete="off" autocapitalize="off" spellcheck="false"
      @keydown.down.prevent="move(1)" @keydown.up.prevent="move(-1)" @keydown.enter.prevent="onEnter"
    >
  </div>
  <p v-if="error" class="workspace-problem" role="alert">{{ error }}</p>
  <WorkspacesProblem class="workspace-problem" />

  <!-- A press on a row leaves the focus in the field. -->
  <div :id="id" ref="list" class="workspace-rows" role="listbox" aria-label="Workspaces" @mousedown.prevent>
    <div class="workspace-scroll">
      <div
        v-if="rows[0] === PATH" :id="`${id}-${PATH}`" class="workspace-pick" role="option" :aria-selected="row === PATH"
        :aria-disabled="busy('path') || undefined" :title="text" @click="run(PATH)" @mousemove="selected = PATH"
      >
        <AppIcon name="folder" :size="14" /><span>Open{{ ' ' }}</span><span class="workspace-text path-line">{{ text }}</span>
      </div>
      <div v-for="g in groups" :key="g.id" role="group" :aria-label="g.name">
        <div class="eyebrow workspace-group">{{ g.name }}</div>
        <div v-for="w in g.workspaces" :key="w.id" class="workspace-row">
          <div
            :id="`${id}-${w.id}`" class="workspace-pick" role="option" :aria-selected="row === w.id" :aria-current="workspaces.isActive(w.id) || undefined"
            :title="[workspaces.partsOf(w.id).label, ...w.folders].join('\n')" @click="run(w.id)" @mousemove="selected = w.id"
          >
            <MarkTile :name="workspaces.partsOf(w.id).label" />
            <span class="workspace-text">
              <span class="workspace-label">{{ workspaces.partsOf(w.id).label }}</span>
              <span v-if="workspaces.partsOf(w.id).place" class="workspace-quiet path-line">{{ workspaces.partsOf(w.id).place }}</span>
            </span>
            <span class="workspace-note">{{ w.folders.length ? activity(w.id) : 'No folder' }}</span>
            <span v-if="w.team_board" class="workspace-shared" role="img" aria-label="Team board" title="Team board"><AppIcon name="team" :size="13" /></span>
            <AppIcon v-if="workspaces.isActive(w.id)" class="workspace-check" name="check" :size="14" />
          </div>
          <RouterLink
            class="icon-btn sm" title="Workspace settings" :to="settingsOf(w.id)"
            :aria-label="`Settings of ${workspaces.nameOf(w.id)}`" @click="emit('close')"
          ><AppIcon name="settings" :size="14" /></RouterLink>
        </div>
      </div>
      <div v-if="boards.length" role="group" aria-label="Team boards">
        <div class="eyebrow workspace-group">Team boards</div>
        <div
          v-for="b in boards" :id="`${id}-${b.id}`" :key="b.id" class="workspace-pick" role="option" :aria-selected="row === b.id" :title="b.repositories.join('\n')"
          @click="run(b.id)" @mousemove="selected = b.id"
        >
          <MarkTile :name="b.name" />
          <span class="workspace-text">
            <span class="workspace-label">{{ b.name }}</span>
            <span class="workspace-quiet">{{ whereIs(b) }}</span>
          </span>
          <span v-if="b.missing.length" class="workspace-note">{{ b.missing.length === 1 ? 'No folder' : 'No folders' }}</span>
        </div>
      </div>
      <p v-if="!found.length && !boards.length && text && rows[0] !== PATH" class="workspace-none">No matching workspaces.</p>
    </div>
    <div v-if="rows.includes(PROJECT) || rows.includes(CHOOSE)" class="workspace-line" />
    <div
      v-if="rows.includes(PROJECT)" :id="`${id}-${PROJECT}`" class="workspace-pick workspace-choose" role="option" :aria-selected="row === PROJECT"
      @click="run(PROJECT)" @mousemove="selected = PROJECT"
    ><AppIcon name="add" :size="14" /><span class="workspace-text">New project…</span></div>
    <div
      v-if="rows.includes(CHOOSE)" :id="`${id}-${CHOOSE}`" class="workspace-pick workspace-choose" role="option" :aria-selected="row === CHOOSE"
      :aria-disabled="busy('window') || undefined" @click="run(CHOOSE)" @mousemove="selected = CHOOSE"
    ><AppIcon name="add" :size="14" /><span class="workspace-text">Open folder…</span></div>
  </div>
</template>

<style scoped>
.workspace-rows {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  margin-top: 6px;
}
.workspace-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.workspace-group {
  padding: 6px 8px 4px;
}
.workspace-row {
  display: flex;
  align-items: center;
  gap: 2px;
}
.workspace-pick {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
  min-height: 32px;
  padding: 4px 8px;
  border-radius: var(--r-sm);
  cursor: pointer;
}
.workspace-pick[aria-selected='true'] {
  background: var(--bg-active);
}
.workspace-pick > svg {
  color: var(--ink-3);
}
.workspace-pick > .workspace-check {
  color: var(--ink);
}
.workspace-text {
  flex: 1;
  min-width: 0;
}
.workspace-text > span {
  display: block;
}
.workspace-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.workspace-quiet {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.workspace-note {
  flex: none;
  font-size: var(--fs-10);
  color: var(--ink-3);
}
.workspace-shared {
  flex: none;
  display: flex;
  color: var(--ink-3);
}
.workspace-line {
  flex: none;
  height: 1px;
  margin: 6px -6px;
  background: var(--rule);
}
.workspace-choose {
  flex: none;
}
.workspace-problem,
.workspace-none {
  margin: 0;
  padding: 6px 8px;
  font-size: var(--fs-sm);
}
.workspace-problem {
  color: var(--err-ink);
}
.workspace-none {
  color: var(--ink-3);
}
</style>
