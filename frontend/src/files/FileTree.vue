<script setup lang="ts">
// The files of every folder of the workspace, as a tree. One row takes the
// focus with Tab; the arrow keys go on from there. What can be done with a row is in its menu,
// which a press with the other button of the mouse opens too.
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';
import { useMedia } from '../lib/useSize';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import LoadingLines from '../ui/LoadingLines.vue';
import RenameField from '../ui/RenameField.vue';
import { useEditorTabsStore } from './editorTabs';
import { useEntries, type Made } from './entries';
import { fileIcon } from './fileIcon';
import { useFileTreeStore, type FileRow } from './fileTree';
import { useFolderChanges } from './folderChanges';

const emit = defineEmits<{ chosen: [] }>();
const tree = useFileTreeStore();
const tabs = useEditorTabsStore();
useFolderChanges(() => tree.openFolders, tree.lookAgain);

const host = ref<HTMLElement | null>(null);
const shownRow = computed(() => tree.rows.find((row) => !row.isFolder && row.path === tabs.activeId));
const reached = computed(() => tree.rows.find((row) => row.id === tree.at) ?? shownRow.value ?? tree.rows[0]);

async function go(row: FileRow | undefined) {
  if (!row) return;
  tree.at = row.id;
  await nextTick();
  host.value?.querySelector<HTMLElement>(`[data-row="${CSS.escape(row.id)}"]`)?.focus();
}
watch(() => tree.wanted, (wanted) => {
  if (!wanted) return;
  tree.wanted = false;
  void go(reached.value);
}, { immediate: true, flush: 'post' });
watch(() => shownRow.value?.id, (id) => {
  if (!id) return;
  tree.at = id;
  host.value?.querySelector<HTMLElement>(`[data-row="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'nearest' });
}, { flush: 'post' });

/** One click or Space looks at a file; a double click or Enter opens it to stay. */
function choose(row: FileRow, options: { keep?: boolean; focus?: boolean } = {}) {
  tree.at = row.id;
  if (row.isFolder) tree.toggle(row);
  else {
    tabs.openFile(row.root, row.path, options);
    emit('chosen');
  }
}

const entries = useEntries();
type Command = 'new-file' | 'new-folder' | 'rename' | 'delete';
const NEW: MenuItem<Command>[] = [{ id: 'new-file', label: 'New file', icon: 'file' }, { id: 'new-folder', label: 'New folder', icon: 'folder' }];
const CHANGE: MenuItem<Command>[] = [{ id: 'rename', label: 'Rename', icon: 'edit', separated: true }, { id: 'delete', label: 'Delete', icon: 'trash', danger: true }];
const itemsOf = (row: FileRow) => (row.level === 1 ? NEW : row.isFolder ? [...NEW, ...CHANGE] : CHANGE);

/** The row under the pointer, and the one whose menu is open. Only they and the one with the focus have a menu. */
const pointed = ref('');
const menu = ref('');
const byFinger = useMedia('(hover: none)');
const hasMenu = (row: FileRow) => byFinger.value || row === reached.value || [pointed.value, menu.value].includes(row.id);

function pick(id: Command, row: FileRow) {
  if (id === 'rename') tree.naming = { row: row.id };
  else if (id === 'delete') void remove(row);
  else tree.begin(id === 'new-folder' ? 'dir' : 'file', row);
}

/** What the open field in the list is for: another name for this row, or something new in it. */
const naming = (row: FileRow) => (tree.naming?.row === row.id ? tree.naming.make ?? 'rename' : '');
onBeforeUnmount(() => { tree.naming = null; });
async function make(type: Made, row: FileRow, name: string) {
  const path = await entries.make(type, row.root, row.path, name);
  if (type === 'dir') return named(row.root, path);
  tree.naming = null;
  tabs.openFile(row.root, path, { keep: true, focus: true });
  emit('chosen');
}
const rename = async (row: FileRow, name: string) => named(row.root, await entries.rename(row, name));
/** The field is gone. The focus that it had goes to the row, and one that is elsewhere by now stays. */
async function named(root: string, path: string) {
  tree.naming = null;
  await nextTick();
  if (document.activeElement === document.body) await go(tree.rows.find((r) => r.root === root && r.path === path));
}
/** The field was left without a new name, by a key or by a press somewhere else. */
function leaveName(row: FileRow) {
  const byKey = host.value?.contains(document.activeElement);
  if (!tree.naming) return;
  tree.naming = null;
  if (byKey) void go(row);
}

async function remove(row: FileRow) {
  if (await entries.remove(row)) void go(tree.rows.find((r) => r.id === row.parent));
}

function onKey(e: KeyboardEvent, row: FileRow) {
  if (e.metaKey || e.ctrlKey || e.altKey || e.target !== e.currentTarget) return;
  const all = tree.rows;
  const i = all.indexOf(row);
  if (e.key === 'ArrowDown') void go(all[i + 1]);
  else if (e.key === 'ArrowUp') void go(all[i - 1]);
  else if (e.key === 'Home') void go(all[0]);
  else if (e.key === 'End') void go(all.at(-1));
  else if (e.key === 'ArrowRight' && row.isFolder) {
    if (!row.open) tree.toggle(row);
    else if (all[i + 1]?.parent === row.id) void go(all[i + 1]);
  } else if (e.key === 'ArrowLeft') {
    if (row.open) tree.toggle(row);
    else void go(all.find((r) => r.id === row.parent));
  } else if (e.key === 'Enter') choose(row, { keep: true, focus: true });
  else if (e.key === ' ') choose(row);
  else if (e.key === 'F2' && row.level > 1) pick('rename', row);
  else if (e.key === 'Delete' && row.level > 1) pick('delete', row);
  else return;
  e.preventDefault();
}
</script>

<template>
  <div ref="host" class="file-tree" role="tree" aria-label="Files of the workspace">
    <template v-for="row in tree.rows" :key="row.id">
      <div v-if="naming(row) === 'rename'" class="file-row file-row--naming" :class="{ 'file-row--folder': row.isFolder }" role="none" :style="{ '--level': row.level - 1 }">
        <AppIcon class="file-row__icon" :name="row.isFolder ? 'folder' : fileIcon(row.name)" :size="14" />
        <RenameField :name="row.name" :file="!row.isFolder" label="New name" failed="The name was not changed." :rename="(to) => rename(row, to)" @done="leaveName(row)" />
      </div>
      <div
        v-else class="file-row" :class="{ 'file-row--root': row.level === 1, on: row === shownRow }" :style="{ '--level': row.level - 1 }"
        role="treeitem" :aria-label="row.name" :data-row="row.id" :title="row.path" :tabindex="row === reached ? 0 : -1"
        :aria-level="row.level" :aria-posinset="row.place" :aria-setsize="row.of"
        :aria-expanded="row.isFolder ? row.open : undefined" :aria-selected="row === shownRow"
        @click="choose(row)" @dblclick="!row.isFolder && choose(row, { keep: true, focus: true })" @keydown="onKey($event, row)"
        @pointerenter="pointed = row.id" @contextmenu.prevent="menu = row.id"
      >
        <AppIcon v-if="row.isFolder" class="file-row__turn" :class="{ open: row.open }" name="chevron-right" :size="12" />
        <AppIcon class="file-row__icon" :name="row.isFolder ? 'folder' : fileIcon(row.name)" :size="14" />
        <span class="file-row__name">{{ row.name }}</span>
        <span v-if="hasMenu(row)" class="file-row__more" @dblclick.stop>
          <AppMenu
            :items="itemsOf(row)" :label="`More for “${row.name}”`" button-class="icon-btn sm" :disabled="entries.deleting.busy(row.id)"
            :open="menu === row.id" @update:open="menu = $event ? row.id : ''" @select="pick($event, row)"
          />
        </span>
      </div>
      <div v-if="tree.naming?.make && naming(row)" class="file-row file-row--naming" role="none" :style="{ '--level': row.level }">
        <AppIcon class="file-row__icon" :name="tree.naming.make === 'dir' ? 'folder' : 'file'" :size="14" />
        <RenameField
          name="" :label="tree.naming.make === 'dir' ? 'Folder name' : 'File name'" :failed="tree.naming.make === 'dir' ? 'The folder was not created.' : 'The file was not created.'"
          :rename="(name) => make(tree.naming!.make!, row, name)" @done="leaveName(row)"
        />
      </div>
      <div v-else-if="row.note" class="file-note" :style="{ '--level': row.level }" :role="row.note === 'failed' ? 'alert' : undefined">
        <template v-if="row.note === 'failed'">
          The folder could not be opened. {{ row.problem }}
          <button type="button" class="link" @click="tree.load(row.root, row.path)">Try again</button>
        </template>
        <LoadingLines v-else-if="row.note === 'loading'" class="file-note__loading" :lines="1" />
        <template v-else>Empty</template>
      </div>
    </template>
  </div>
</template>

<style scoped>
.file-tree {
  padding: 0 6px 12px;
}
.file-row {
  display: flex;
  align-items: center;
  gap: 6px;
  /* A file stands under the icon of its folder, which has an arrow in front. */
  padding: 0 8px 0 calc(6px + var(--level) * 14px + 18px);
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  color: var(--ink-2);
  cursor: pointer;
  user-select: none;
}
.file-row:not(.file-row--naming) { /* while it is named, an error can stand below */
  height: max(26px, var(--touch));
}
.file-row[aria-expanded] {
  padding-left: calc(6px + var(--level) * 14px);
}
.file-row--root {
  font-weight: var(--fw-medium);
  color: var(--ink);
}
.file-row:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.file-row.on {
  background: var(--bg-active);
  color: var(--ink);
}
.file-row:focus-visible {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.file-row--naming {
  align-items: flex-start;
  padding-right: 2px;
  cursor: default;
}
.file-row--naming > .file-row__icon {
  flex: none;
  margin-top: calc((max(28px, var(--touch)) - 14px) / 2);
}
.file-row__more {
  display: flex;
  margin: 0 -6px 0 auto;
}
@media (hover: hover) {
  .file-row:not(:hover, :focus-within) > .file-row__more:not(:has([aria-expanded='true'])) {
    position: absolute;
    width: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
}
.file-row__turn {
  transition: transform var(--dur-hover);
}
.file-row__turn.open {
  transform: rotate(90deg);
}
.file-row__turn,
.file-row__icon {
  color: var(--ink-3);
}
.file-row__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.file-note {
  padding: 4px 8px 4px calc(24px + var(--level) * 14px);
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.file-note__loading {
  padding: 4px 0;
}
.file-note[role='alert'] {
  color: var(--err-ink);
}
@media (pointer: coarse) {
  .file-row:not(.file-row--naming) {
    height: max(36px, var(--touch));
  }
}
</style>
