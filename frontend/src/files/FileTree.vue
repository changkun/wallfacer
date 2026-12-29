<script setup lang="ts">
// The files of every folder of the workspace, as a tree. One row takes the
// focus with Tab; the arrow keys go on from there.
import { computed, nextTick, ref, watch } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import LoadingLines from '../ui/LoadingLines.vue';
import { useEditorTabsStore } from './editorTabs';
import { fileIcon } from './fileIcon';
import { useFileTreeStore, type FileRow } from './fileTree';
import { useFolderChanges } from './folderChanges';

const emit = defineEmits<{ chosen: [] }>();
const tree = useFileTreeStore();
const tabs = useEditorTabsStore();
useFolderChanges(() => tree.openFolders, tree.lookAgain);

const host = ref<HTMLElement | null>(null);
const at = ref('');
const shownRow = computed(() => tree.rows.find((row) => !row.isFolder && row.path === tabs.activeId));
const reached = computed(() => tree.rows.find((row) => row.id === at.value) ?? shownRow.value ?? tree.rows[0]);

async function go(row: FileRow | undefined) {
  if (!row) return;
  at.value = row.id;
  await nextTick();
  host.value?.querySelector<HTMLElement>(`[data-row="${CSS.escape(row.id)}"]`)?.focus();
}
watch(() => tree.wanted, (wanted) => {
  if (!wanted) return;
  tree.wanted = false;
  void go(reached.value);
}, { immediate: true, flush: 'post' });
watch(() => shownRow.value?.id, (id) => {
  if (id) host.value?.querySelector<HTMLElement>(`[data-row="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'nearest' });
}, { flush: 'post' });

/** One click or Space looks at a file; a double click or Enter opens it to stay. */
function choose(row: FileRow, options: { keep?: boolean; focus?: boolean } = {}) {
  at.value = row.id;
  if (row.isFolder) tree.toggle(row);
  else {
    tabs.openFile(row.root, row.path, options);
    emit('chosen');
  }
}

function onKey(e: KeyboardEvent, row: FileRow) {
  if (e.metaKey || e.ctrlKey || e.altKey) return;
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
  else return;
  e.preventDefault();
}
</script>

<template>
  <div ref="host" class="file-tree" role="tree" aria-label="Files of the workspace">
    <template v-for="row in tree.rows" :key="row.id">
      <div
        class="file-row" :class="{ 'file-row--root': row.level === 1, on: row === shownRow }" :style="{ '--level': row.level - 1 }"
        role="treeitem" :data-row="row.id" :title="row.path" :tabindex="row === reached ? 0 : -1"
        :aria-level="row.level" :aria-posinset="row.place" :aria-setsize="row.of"
        :aria-expanded="row.isFolder ? row.open : undefined" :aria-selected="row === shownRow"
        @click="choose(row)" @dblclick="!row.isFolder && choose(row, { keep: true, focus: true })" @keydown="onKey($event, row)"
      >
        <AppIcon v-if="row.isFolder" class="file-row__turn" :class="{ open: row.open }" name="chevron-right" :size="12" />
        <AppIcon class="file-row__icon" :name="row.isFolder ? 'folder' : fileIcon(row.name)" :size="14" />
        <span class="file-row__name">{{ row.name }}</span>
      </div>
      <div v-if="row.note" class="file-note" :style="{ '--level': row.level }" :role="row.note === 'failed' ? 'alert' : undefined">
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
  height: max(26px, var(--touch));
  /* A file stands under the icon of its folder, which has an arrow in front. */
  padding: 0 8px 0 calc(6px + var(--level) * 14px + 18px);
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  color: var(--ink-2);
  cursor: pointer;
  user-select: none;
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
  .file-row {
    height: max(36px, var(--touch));
  }
}
</style>
