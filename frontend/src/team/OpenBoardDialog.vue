<script setup lang="ts">
// Asks where the repositories of a board of the team are on this computer, before it can be
// opened here.
import { computed, ref, watch } from 'vue';
import FolderChooser from '../shell/FolderChooser.vue';
import { shortPath } from '../lib/workspaceName';
import { useUiStore } from '../stores/ui';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import AppIcon from '../ui/AppIcon.vue';
import { shortRepository } from './board';
import { useOpenBoard } from './openBoard';

const ui = useUiStore();
const openBoard = useOpenBoard();
const board = computed(() => ui.openBoard);

const folders = ref<string[]>([]);
watch(board, () => { folders.value = []; });
const missing = computed(() => board.value?.missing ?? []);
const opening = useAction((id: string, chosen: string[]) => openBoard(id, chosen), { failed: 'The board was not opened.', inline: true });
const close = () => { ui.openBoard = null; };

/** The last one opens the board. A folder that is not one of the repositories is not kept. */
async function use(path: string) {
  const all = [...folders.value.filter((f) => f !== path), path];
  if (all.length < missing.value.length) {
    folders.value = all;
    return;
  }
  if (await opening.run(board.value!.id, all)) close();
}
</script>

<template>
  <AppDialog
    :open="!!board" :title="`Open ${board?.name ?? 'the board'}`" @close="close"
    :description="missing.length === 1 ? 'Choose the folder that has its repository on this computer.' : 'Choose the folders that have its repositories on this computer.'"
  >
    <div v-if="board" class="open-board">
      <ul aria-label="Repositories that are not in a workspace here">
        <li v-for="repository in missing" :key="repository"><AppIcon name="branch" :size="14" /> {{ shortRepository(repository) }}</li>
      </ul>
      <ul v-if="folders.length" aria-label="Folders that you have chosen">
        <li v-for="path in folders" :key="path">
          <AppIcon name="folder" :size="14" /> <span class="path-line">{{ shortPath(path) }}</span>
          <button type="button" class="icon-btn sm" :aria-label="`Remove ${path}`" @click="folders = folders.filter((f) => f !== path)"><AppIcon name="close" :size="13" /></button>
        </li>
      </ul>
      <p v-if="opening.error.value" class="open-board__error" role="alert">{{ opening.error.value }}</p>
      <FolderChooser :label="folders.length ? 'Choose the next folder…' : 'Choose a folder…'" verb="Use" failed="The folder was not taken." :use="use" />
    </div>
  </AppDialog>
</template>

<style scoped>
.open-board {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.open-board > ul {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.open-board li {
  display: flex;
  align-items: center;
  gap: 8px;
}
.open-board li > svg {
  flex: none;
  color: var(--ink-3);
}
.open-board__error {
  margin: 0;
  color: var(--err-ink);
}
</style>
