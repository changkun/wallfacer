<script setup lang="ts">
// The folders of a workspace, to remove some and to add others.
import { ref } from 'vue';
import { plural } from '../../lib/format';
import AppIcon from '../../ui/AppIcon.vue';
import { shortPath } from '../../lib/workspaceName';
import FolderChooser from '../../shell/FolderChooser.vue';

const props = defineProps<{
  folders: string[];
  /** How many specs the app has of a folder. */
  specs?: (path: string) => number;
  busy?: boolean;
  add: (path: string) => Promise<unknown>;
}>();
const emit = defineEmits<{ remove: [path: string] }>();

const kept = (path: string) => props.specs?.(path) ?? 0;
/** The folder whose specs go out of sight, while the person is asked. */
const asking = ref('');
function remove(path: string) {
  asking.value = '';
  emit('remove', path);
}
</script>

<template>
  <div class="workspace-folders">
    <ul v-if="folders.length" aria-label="Folders">
      <li v-for="path in folders" :key="path">
        <AppIcon name="folder" :size="14" />
        <span class="path-line" :title="path">{{ shortPath(path) }}</span>
        <button
          type="button" class="icon-btn sm" :aria-label="`Remove ${path}`" :disabled="busy || folders.length === 1"
          :title="folders.length === 1 ? 'A workspace needs at least one folder' : 'Remove from workspace'"
          @click="kept(path) ? asking = path : remove(path)"
        ><AppIcon name="close" :size="13" /></button>
        <div v-if="asking === path" class="workspace-folders__ask" role="alert">
          <span>{{ plural(kept(path), 'spec') }} in the app will be hidden until you add the folder again.</span>
          <button type="button" class="btn quiet" @click="asking = ''">Cancel</button>
          <button type="button" class="btn" :disabled="busy" @click="remove(path)">Remove</button>
        </div>
      </li>
    </ul>
    <FolderChooser label="Add folder…" verb="Add" failed="The folder was not added." :use="add" />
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
  flex-wrap: wrap;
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
.workspace-folders__ask {
  display: flex;
  flex: 1 1 100%;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 0 6px 8px 22px;
  font-size: var(--fs-sm);
  color: var(--ink-2);
}
.workspace-folders__ask > span {
  flex: 1 1 200px;
}
.workspace-folders li > span {
  flex: 1;
  min-width: 0;
  font-size: var(--fs-sm);
}
</style>
