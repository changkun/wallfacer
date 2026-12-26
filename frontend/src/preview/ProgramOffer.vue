<script setup lang="ts">
// How the app of the workspace starts, while nobody has said it: what its repositories
// say, to take or to change, or the empty lines where they say nothing.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { AppProgram, FoundPrograms } from '../api/types.gen';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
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
  async (signal) => (await api<Full<FoundPrograms>>('GET', inWorkspace('/previews/proposals'), undefined, signal)).programs,
  { reloadOn: [() => workspace.foldersKey] },
);
const programs = computed(() => (found.data.value ?? []).map((f) => f.program));
const files = computed(() => (found.data.value ?? []).map((f) => f.file));

const changing = ref(false);
const taking = useAction(() => props.take(programs.value), { failed: 'The app was not started.' });
</script>

<template>
  <LoadState :of="found" failed="What the repositories say could not be read." :is-empty="(got) => !got.length">
    <ProgramForm v-if="changing" :programs="programs" :folders="workspace.folders" verb="Start" :save="take" @close="changing = false" />
    <section v-else class="offer" aria-label="Proposal">
      <p>The app seems to start like this. It is kept for all tasks of this workspace.</p>
      <ProgramCommands :programs="programs" :files="files" />
      <div class="offer__actions">
        <button type="button" class="btn" :disabled="taking.busy()" @click="taking.run()">Start like this</button>
        <button type="button" class="btn quiet" @click="changing = true">Something else</button>
      </div>
    </section>
    <template #empty>
      <p class="offer__none">Nothing in the {{ workspace.folders.length > 1 ? 'repositories' : 'repository' }} says how the app starts. Write it down once, and it is kept for all tasks of this workspace.</p>
      <ProgramForm v-if="changing" :programs="[]" :folders="workspace.folders" verb="Start" :save="take" @close="changing = false" />
      <div v-else><button type="button" class="btn" @click="changing = true">Say how it starts…</button></div>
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
