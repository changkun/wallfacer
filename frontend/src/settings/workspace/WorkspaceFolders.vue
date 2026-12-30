<script setup lang="ts">
// The folders of a workspace, to remove some and to add others.
import { ref } from 'vue';
import type { Workspace } from '../../api/types';
import { shortPath } from '../../lib/workspaceName';
import AppIcon from '../../ui/AppIcon.vue';
import SettingsCard from '../../ui/SettingsCard.vue';
import NewFolder from './NewFolder.vue';
import { useSaving } from './saving';

const props = defineProps<{ workspace: Workspace }>();
const { save, busy } = useSaving(() => props.workspace);

const kept = (path: string) => props.workspace.specs_at[path]?.kept ?? 0;
/** The folder whose specs go out of sight, while the person is asked. */
const asking = ref('');
function remove(path: string) {
  asking.value = '';
  save({ folders: props.workspace.folders.filter((f) => f !== path) });
}

/** Whether another folder is being added; a workspace without any needs its first. */
const adding = ref(!props.workspace.folders.length);
const opener = ref<HTMLElement | null>(null);
function added() {
  adding.value = false;
  opener.value?.focus();
}
</script>

<template>
  <SettingsCard title="Folders">
    <template #state>
      <button ref="opener" type="button" class="icon-btn sm at-end" aria-label="Add folder" title="Add folder" :aria-expanded="adding" @click="adding = !adding"><AppIcon name="add" :size="14" /></button>
    </template>
    <div v-for="path in workspace.folders" :key="path" class="row folder">
      <AppIcon name="folder" :size="14" />
      <span class="folder__path path-line" :title="path">{{ shortPath(path) }}</span>
      <!-- A workspace keeps its last folder. -->
      <button
        v-if="workspace.folders.length > 1" type="button" class="icon-btn sm at-end" :aria-label="t('Remove {0}', path)" title="Remove" :disabled="busy('folders')"
        @click="kept(path) ? asking = path : remove(path)"
      ><AppIcon name="close" :size="13" /></button>
      <div v-if="asking === path" class="folder__ask" role="alert">
        <span>{{ tn(kept(path), '{0} spec in the app will be hidden until you add the folder again.', '{0} specs in the app will be hidden until you add the folder again.') }}</span>
        <span class="folder__do">
          <button type="button" class="btn quiet" @click="asking = ''">Cancel</button>
          <button type="button" class="btn" :disabled="busy('folders')" @click="remove(path)">Remove</button>
        </span>
      </div>
    </div>
    <NewFolder v-if="adding" :workspace="workspace" @added="added" />
  </SettingsCard>
</template>

<style scoped>
.folder {
  flex-wrap: wrap;
  row-gap: 0;
}
.folder > svg {
  color: var(--ink-3);
}
.folder__path {
  flex: 1;
  min-width: 0;
  font-size: var(--fs-base);
}
.folder__ask {
  display: flex;
  flex: 1 1 100%;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 0 0 6px calc(14px + var(--gap-inline));
  color: var(--ink-2);
  font-size: var(--fs-sm);
}
.folder__ask > :first-child {
  flex: 1 1 200px;
}
.folder__do {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
}
</style>
