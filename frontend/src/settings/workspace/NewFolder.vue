<script setup lang="ts">
// The field in which a folder is added to a workspace. It is there only while one is.
import { onMounted } from 'vue';
import type { Workspace } from '../../api/types';
import { t } from '../../i18n';
import { useFolderChoice } from '../../shell/useFolderChoice';
import { useWorkspacesStore } from '../../stores/workspaces';

const props = defineProps<{ workspace: Workspace }>();
const emit = defineEmits<{ added: [] }>();
const workspaces = useWorkspacesStore();

const { typed, field, choose, enter, busy, error } = useFolderChoice(async (path) => {
  const { id, folders } = props.workspace;
  const after = await workspaces.update(id, { folders: [...folders, path] });
  if (after.folders.length === folders.length) throw new Error(t('This folder is already in the workspace.'));
  emit('added');
}, t('The folder was not added.'));
onMounted(() => field.value?.focus());
</script>

<template>
  <form class="row new-folder" @submit.prevent="enter">
    <input
      ref="field" v-model="typed" class="field" type="text" aria-label="Folder path" placeholder="~/projects/my-app" :aria-invalid="error !== ''"
      autocomplete="off" autocapitalize="off" spellcheck="false"
    >
    <span class="new-folder__do">
      <button v-if="workspaces.folderWindow" type="button" class="btn ghost" :disabled="busy()" @click="choose">Browse…</button>
      <button type="submit" class="btn" :disabled="!typed.trim() || busy('path')">Add</button>
    </span>
    <p v-if="error" class="new-folder__error" role="alert">{{ error }}</p>
  </form>
</template>

<style scoped>
.new-folder {
  flex-wrap: wrap;
  gap: 8px;
}
.new-folder > .field {
  flex: 1 1 200px;
  width: 0;
}
.new-folder__do {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}
.new-folder__error {
  flex: 1 1 100%;
  margin: 0;
  color: var(--err-ink);
  font-size: var(--fs-sm);
}
</style>
