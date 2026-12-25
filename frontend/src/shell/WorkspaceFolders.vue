<script setup lang="ts">
// The folders of a workspace, with the ways to add one: the system's own
// dialog, or the list of the server's folders where there is none.
import { ref } from 'vue';
import { api, ApiError } from '../api/client';
import AppIcon from '../ui/AppIcon.vue';
import { useAction } from '../ui/action';
import { shortPath } from '../lib/workspaceName';
import FolderBrowser from './FolderBrowser.vue';

const props = defineProps<{
  folders: string[];
  busy?: boolean;
  /** Keeps the last folder: a workspace that exists cannot be without one. */
  keepOne?: boolean;
}>();
const emit = defineEmits<{ add: [path: string]; remove: [path: string] }>();

const browsing = ref(false);
const noSystemDialog = ref(false);

function add(path: string) {
  if (!props.folders.includes(path)) emit('add', path);
}

const choosing = useAction(async () => {
  try {
    const { path } = await api<{ path?: string }>('POST', '/api/workspaces/pick-folder');
    if (path) add(path);
  } catch (e) {
    // The server runs without a desktop, as in the cloud.
    if (!(e instanceof ApiError && e.code === 'folder_picker_unavailable')) throw e;
    noSystemDialog.value = true;
    browsing.value = true;
  }
}, { failed: 'The folder dialog was not opened.' });
</script>

<template>
  <div class="workspace-folders">
    <ul v-if="folders.length" aria-label="Folders of the workspace">
      <li v-for="path in folders" :key="path">
        <AppIcon name="folder" :size="14" />
        <span :title="path">{{ shortPath(path) }}</span>
        <button
          type="button" class="icon-btn sm" :aria-label="`Remove ${path}`" :disabled="busy || (keepOne && folders.length === 1)"
          :title="keepOne && folders.length === 1 ? 'A workspace needs at least one folder' : 'Remove from the workspace'"
          @click="emit('remove', path)"
        ><AppIcon name="close" :size="13" /></button>
      </li>
    </ul>
    <div class="workspace-folders-add">
      <button v-if="!noSystemDialog" type="button" class="btn sm" :disabled="busy || choosing.busy()" @click="choosing.run()">
        <AppIcon name="folder" :size="13" /> {{ folders.length ? 'Add a folder…' : 'Choose a folder…' }}
      </button>
      <button type="button" class="btn sm ghost" :aria-expanded="browsing" @click="browsing = !browsing">
        {{ browsing ? 'Close the list' : 'Pick from a list' }}
      </button>
    </div>
    <FolderBrowser v-if="browsing" :added="folders" :busy="busy" @add="add" />
  </div>
</template>

<style scoped>
.workspace-folders {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.workspace-folders > ul {
  margin: 0;
  padding: 0;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  list-style: none;
}
.workspace-folders li {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 34px;
  padding: 0 6px 0 12px;
}
.workspace-folders li + li {
  border-top: 1px solid var(--rule);
}
.workspace-folders li > svg {
  color: var(--ink-3);
}
.workspace-folders li > span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font: 500 12px/1.4 var(--font-mono);
}
.workspace-folders-add {
  display: flex;
  gap: 8px;
}
</style>
