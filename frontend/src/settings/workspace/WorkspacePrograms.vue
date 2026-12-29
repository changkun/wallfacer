<script setup lang="ts">
// How the app of a workspace starts, for the previews of its tasks.
import { ref } from 'vue';
import type { Workspace } from '../../api/types';
import type { AppProgram } from '../../api/types.gen';
import ProgramCommands from '../../preview/ProgramCommands.vue';
import ProgramForm from '../../preview/ProgramForm.vue';
import SettingsCard from '../../ui/SettingsCard.vue';

defineProps<{ workspace: Workspace; save: (programs: AppProgram[]) => Promise<unknown> }>();
const changing = ref(false);
</script>

<template>
  <SettingsCard v-if="changing" title="Start command">
    <ProgramForm class="start-command__form" :programs="workspace.programs" :folders="workspace.folders" verb="Save" :save="save" @close="changing = false" />
  </SettingsCard>
  <SettingsCard v-else title="Start command" bare>
    <div class="row start-command">
      <span class="row-title start-command__name">Start command</span>
      <ProgramCommands v-if="workspace.programs.length" class="start-command__set" :programs="workspace.programs" :folders="workspace.folders" />
      <button v-if="workspace.programs.length" type="button" class="btn quiet" aria-label="Edit start command" @click="changing = true">Edit…</button>
      <button v-else type="button" class="btn quiet" aria-label="Add start command" @click="changing = true">Add…</button>
    </div>
  </SettingsCard>
</template>

<style scoped>
.start-command__name {
  flex: none;
  margin-right: auto;
}
.start-command__set {
  min-width: 0;
}
/* As wide as the rows, and in it the edges of their words. */
.start-command__form {
  max-width: none;
  padding: 4px 14px 0;
}
/* Beside its name, a command would be broken into many lines. */
@container (max-width: 560px) {
  .start-command {
    flex-wrap: wrap;
    row-gap: 0;
  }
  .start-command__name {
    line-height: var(--h-control);
  }
  .start-command__set {
    flex: 1 1 100%;
    order: 1;
  }
}
</style>
