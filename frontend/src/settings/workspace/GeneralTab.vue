<script setup lang="ts">
// What a workspace is called and made of, how much goes on in it at once, and deleting it.
import { ref, watch } from 'vue';
import type { Workspace } from '../../api/types';
import { workspaceLabel } from '../../lib/workspaceName';
import WorkspaceSpecs from '../../plan/WorkspaceSpecs.vue';
import AppSwitch from '../../ui/AppSwitch.vue';
import SettingsCard from '../../ui/SettingsCard.vue';
import DeleteWorkspace from './DeleteWorkspace.vue';
import { useSaving } from './saving';
import WorkspaceFolders from './WorkspaceFolders.vue';
import WorkspaceLimits from './WorkspaceLimits.vue';

const props = defineProps<{ workspace: Workspace }>();
const { save, busy } = useSaving(() => props.workspace);

// What was typed stays when the server does not take it.
const name = ref('');
watch(() => props.workspace.name, (now) => { name.value = now; }, { immediate: true });
function rename() {
  const wanted = name.value.trim();
  if (wanted !== props.workspace.name) save({ name: wanted });
}
</script>

<template>
  <SettingsCard title="General" bare>
    <label class="row">
      <span class="row-main"><span class="row-title">Name</span></span>
      <span class="row-end general__name">
        <input v-model="name" class="field" type="text" :placeholder="workspaceLabel('', workspace.folders)" autocomplete="off" @change="rename" @keydown.enter.prevent="rename">
      </span>
    </label>
    <WorkspaceSpecs v-if="workspace.folders.length" :workspace="workspace" :busy="busy" @save="save" />
    <WorkspaceLimits :workspace="workspace" />
    <div class="row">
      <span class="row-main"><span class="row-title">Share notes with agents</span></span>
      <AppSwitch class="row-end" :on="!workspace.notes_hidden" label="Share notes with agents" hide-label :busy="busy('notes_hidden')" @change="save({ notes_hidden: !$event })" />
    </div>
  </SettingsCard>
  <WorkspaceFolders :workspace="workspace" />
  <DeleteWorkspace :workspace="workspace" />
</template>

<style scoped>
.general__name {
  width: min(320px, 60%);
}
</style>
