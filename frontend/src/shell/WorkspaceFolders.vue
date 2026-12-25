<script setup lang="ts">
// The folders of a workspace, to remove some and to add others.
import AppIcon from '../ui/AppIcon.vue';
import { shortPath } from '../lib/workspaceName';
import FolderChooser from './FolderChooser.vue';

defineProps<{
  folders: string[];
  busy?: boolean;
  add: (path: string) => Promise<unknown>;
}>();
const emit = defineEmits<{ remove: [path: string] }>();
</script>

<template>
  <div class="workspace-folders">
    <ul v-if="folders.length" aria-label="Folders of the workspace">
      <li v-for="path in folders" :key="path">
        <AppIcon name="folder" :size="14" />
        <span class="path-line" :title="path">{{ shortPath(path) }}</span>
        <button
          type="button" class="icon-btn sm" :aria-label="`Remove ${path}`" :disabled="busy || folders.length === 1"
          :title="folders.length === 1 ? 'A workspace needs at least one folder' : 'Remove from the workspace'"
          @click="emit('remove', path)"
        ><AppIcon name="close" :size="13" /></button>
      </li>
    </ul>
    <FolderChooser label="Add a folder…" verb="Add" failed="The folder was not added." :use="add" />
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
  font: 500 12px/1.4 var(--font-mono);
}
</style>
