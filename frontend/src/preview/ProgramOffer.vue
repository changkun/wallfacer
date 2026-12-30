<script setup lang="ts">
// How the app of the workspace starts, while no command is set: what its repositories
// suggest, to take or to change, or the empty fields where nothing was found.
import { computed, ref } from 'vue';
import type { AppProgram, FoundHook } from '../api/types.gen';
import { CHECKOUT, missingIn } from '../hooks/hooks';
import { t } from '../i18n';
import { HOOK_MOMENT } from '../lib/labels';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import ProgramCommands from './ProgramCommands.vue';
import ProgramForm from './ProgramForm.vue';
import { placeOf } from './programs';

const props = defineProps<{
  /** Saves the programs, and the hooks that get a working copy ready for them, and starts the app. */
  take: (programs: AppProgram[], hooks: FoundHook[]) => Promise<unknown>;
}>();

const workspace = useOpenWorkspaceStore();
const found = useResource(async (signal) => {
  const [{ programs }, { hooks }] = await Promise.all([call('GET /previews/proposals', { signal }), call('GET /hooks/proposals', { signal })]);
  return { programs, hooks: hooks.filter((h) => h.moment === CHECKOUT) };
}, { reloadOn: [() => workspace.foldersKey] });
const programs = computed(() => (found.data.value?.programs ?? []).map((f) => f.program));
const files = computed(() => (found.data.value?.programs ?? []).map((f) => f.file));

const refused = ref<FoundHook[]>([]);
const hooks = computed(() => (workspace.state ? missingIn(workspace.state.workspace, found.data.value?.hooks ?? []) : []).filter((h) => !refused.value.includes(h)));
const whereOf = ({ folder, hook }: FoundHook) => placeOf({ folder, within: hook.within ?? '' });
/** Where one hook runs is clear beside a program that starts in the same place. */
const placed = computed(() => hooks.value.length > 1 || hooks.value.some((h) => programs.value.some((p) => placeOf(p) !== whereOf(h))));

const changing = ref(false);
const takeAll = (list: AppProgram[]) => props.take(list, hooks.value);
const taking = useAction(() => takeAll(programs.value), { failed: t('The app was not started.') });
</script>

<template>
  <LoadState :of="found" :lines="3" failed="The start command could not be suggested." :is-empty="(got) => !got.programs.length && !changing">
    <section class="offer" :class="changing ? 'offer--form' : 'offer--card'" aria-label="Suggestion">
      <p v-if="!changing" class="offer__none">Suggested</p>
      <div v-if="hooks.length" class="offer__row">
        <span class="offer__name">{{ HOOK_MOMENT[CHECKOUT] }}</span>
        <ul>
          <li v-for="h in hooks" :key="`${h.folder} ${h.hook.within} ${h.hook.run}`">
            <code>{{ h.hook.run }}</code>
            <span v-if="placed" class="offer__place">in {{ whereOf(h) }}</span>
            <button v-if="changing" type="button" class="icon-btn sm" :aria-label="placed ? t('Remove {0} in {1}', h.hook.run, whereOf(h)) : t('Remove {0}', h.hook.run)" title="Remove" @click="refused.push(h)"><AppIcon name="close" :size="13" /></button>
          </li>
        </ul>
      </div>
      <ProgramForm v-if="changing" :programs="programs" :folders="workspace.folders" verb="Start" :save="takeAll" @close="changing = false" />
      <template v-else>
        <div class="offer__row">
          <span class="offer__name">Start command</span>
          <ProgramCommands :programs="programs" :files="files" />
        </div>
        <div class="offer__actions">
          <button type="button" class="btn" :disabled="taking.busy()" @click="taking.run()">Start</button>
          <button type="button" class="btn quiet" @click="changing = true">Edit…</button>
        </div>
      </template>
    </section>
    <template #empty>
      <p class="offer__none">No start command found.</p>
      <div><button type="button" class="btn" aria-label="Add command" @click="changing = true">Add</button></div>
    </template>
  </LoadState>
</template>

<style scoped>
.offer {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-width: 620px;
  font-size: var(--fs-base);
}
.offer--card {
  padding: 12px 14px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
}
/* In line with the fields below. */
.offer--form .offer__row {
  padding: 0 14px;
}
.offer--form :is(.offer__name, li) {
  min-height: 26px;
}
.offer__row {
  display: grid;
  grid-template-columns: 116px minmax(0, 1fr);
  gap: 2px 8px;
  line-height: 1.6;
}
.offer__name {
  display: flex;
  align-items: center;
  color: var(--ink-2);
}
.offer__row ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.offer__row li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 6px;
}
.offer__row code {
  overflow-wrap: anywhere;
  font: var(--fs-sm) / 1.6 var(--font-mono);
}
.offer__place {
  color: var(--ink-3);
}
.offer__none {
  margin: 0;
  color: var(--ink-2);
}
.offer__actions {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 2px;
}
@media (max-width: 480px) {
  .offer__row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
