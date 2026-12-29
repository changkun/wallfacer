<script setup lang="ts">
// How the app of a workspace starts, for the previews of its tasks.
import { ref, watch } from 'vue';
import type { Workspace } from '../api/types';
import type { AppProgram } from '../api/types.gen';
import ProgramCommands from '../preview/ProgramCommands.vue';
import ProgramForm from '../preview/ProgramForm.vue';

const props = defineProps<{ workspace: Workspace; save: (programs: AppProgram[]) => Promise<unknown> }>();
const changing = ref(false);
watch(() => props.workspace.id, () => { changing.value = false; });
</script>

<template>
  <ProgramForm v-if="changing" :programs="workspace.programs" :folders="workspace.folders" verb="Save" :save="save" @close="changing = false" />
  <div v-else class="card app-programs">
    <ProgramCommands v-if="workspace.programs.length" :programs="workspace.programs" />
    <p v-else>No start command set. Wallfacer suggests one the first time you preview a task.</p>
    <button type="button" class="btn quiet" @click="changing = true">{{ workspace.programs.length ? 'Edit' : 'Add command' }}</button>
  </div>
</template>

<style scoped>
.app-programs {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 8px 10px 14px;
}
.app-programs > :first-child {
  flex: 1;
  min-width: 0;
}
.app-programs > p {
  align-self: center;
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
</style>
