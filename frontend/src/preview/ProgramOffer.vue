<script setup lang="ts">
// How the app of the workspace starts, while no command is set: what its repositories
// suggest, to take or to change, or the empty fields where nothing was found.
import { computed, ref } from 'vue';
import type { AppProgram } from '../api/types.gen';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import ProgramCommands from './ProgramCommands.vue';
import ProgramForm from './ProgramForm.vue';

const props = defineProps<{
  /** Saves the programs, and starts them. */
  take: (programs: AppProgram[]) => Promise<unknown>;
}>();

const workspace = useOpenWorkspaceStore();
const found = useResource(
  async (signal) => (await call('GET /previews/proposals', { signal })).programs,
  { reloadOn: [() => workspace.foldersKey] },
);
const programs = computed(() => (found.data.value ?? []).map((f) => f.program));
const files = computed(() => (found.data.value ?? []).map((f) => f.file));

const changing = ref(false);
const taking = useAction(() => props.take(programs.value), { failed: 'The app was not started.' });
</script>

<template>
  <LoadState :of="found" :lines="3" failed="The start command could not be suggested." :is-empty="(got) => !got.length">
    <ProgramForm v-if="changing" :programs="programs" :folders="workspace.folders" verb="Start" :save="take" @close="changing = false" />
    <section v-else class="offer" aria-label="Suggested start command">
      <p>Suggested start command</p>
      <ProgramCommands :programs="programs" :files="files" />
      <div class="offer__actions">
        <button type="button" class="btn" :disabled="taking.busy()" @click="taking.run()">Start</button>
        <button type="button" class="btn quiet" @click="changing = true">Edit…</button>
      </div>
    </section>
    <template #empty>
      <p class="offer__none">No start command found.</p>
      <ProgramForm v-if="changing" :programs="[]" :folders="workspace.folders" verb="Start" :save="take" @close="changing = false" />
      <div v-else><button type="button" class="btn" @click="changing = true">Add command</button></div>
    </template>
  </LoadState>
</template>

<style scoped>
.offer {
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-width: 620px;
  padding: 12px 14px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  font-size: var(--fs-base);
}
.offer > p,
.offer__none {
  margin: 0;
  color: var(--ink-2);
  line-height: 1.5;
}
.offer__actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
