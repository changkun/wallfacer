<script setup lang="ts">
// What came onto the branch of a repository, who accepted it and what had looked
// at it before. Git has it, so it is there for whoever has the repository, also
// for work that was done on another computer.
import { computed, ref, watch } from 'vue';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { RecordOnly, ShippingRecord } from '../api/types.gen';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import RecordRow from './RecordRow.vue';
import { ONLY, NONE_FOUND } from './record';
import { useShippingStore } from './state';

type Page = Full<ShippingRecord>;

const { page: shipping } = useShippingStore();
const repositories = computed(() => shipping.data.value?.repositories ?? []);
const chosen = ref('');
const repository = computed(() => repositories.value.find((r) => r.folder === chosen.value) ?? repositories.value[0]);
const only = ref<RecordOnly | ''>('');

function read(from: string, signal?: AbortSignal): Promise<Page> {
  const query = new URLSearchParams({ folder: repository.value.folder, from, only: only.value });
  return api<Page>('GET', inWorkspace(`/shipping/record?${query}`), undefined, signal);
}
const first = useResource<Page | null>((signal) => (repository.value ? read('', signal) : Promise.resolve(null)), {
  forgetOn: [() => repository.value?.folder, only],
});
const older = ref<Page[]>([]);
watch(first.data, () => { older.value = []; });
const pages = computed(() => [...(first.data.value ? [first.data.value] : []), ...older.value]);
const changes = computed(() => pages.value.flatMap((p) => p.changes));
const tasks = computed(() => pages.value.flatMap((p) => p.tasks));
const next = computed(() => pages.value.at(-1)?.next ?? '');
const more = useAction(async (from: string) => {
  const page = await read(from);
  if (next.value === from) older.value = [...older.value, page]; // nothing else was chosen meanwhile
}, { failed: 'The rest could not be loaded.' });

const open = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const recorded = computed(() => open.state?.workspace.recorded ?? true);
const keeping = useAction(() => workspaces.update(open.id, { recorded: true }), { failed: 'The change was not saved.', done: 'From now on, commits say who accepted the work' });
</script>

<template>
  <LoadState :of="shipping" failed="The repositories could not be loaded." :is-empty="(all) => !all.repositories.length">
    <p v-if="!recorded" class="record__note">
      The commits of this workspace do not say who accepted the work.
      <button type="button" class="btn quiet" :disabled="keeping.busy()" title="Everybody who can read the repository sees it" @click="keeping.run()">Have them say it</button>
    </p>
    <div class="record__choices">
      <AppSelect
        v-if="repositories.length > 1" small :model-value="repository!.folder" aria-label="Repository"
        :options="repositories.map((r) => ({ value: r.folder, label: r.name }))" @update:model-value="chosen = $event"
      />
      <AppSelect v-model="only" small aria-label="Changes" :options="ONLY" />
    </div>
    <LoadState :of="first" failed="The record could not be loaded.">
      <ul v-if="changes.length" class="record__rows">
        <RecordRow v-for="change in changes" :key="change.commit" :change="change" :tasks="tasks" :url="repository!.url" />
      </ul>
      <p v-else class="record__note">{{ next ? 'None among the newest changes.' : NONE_FOUND[only] }}</p>
      <button v-if="next" type="button" class="btn quiet record__more" :disabled="more.busy()" @click="more.run(next)">Show older ones</button>
    </LoadState>
    <template #empty><p class="record__note">No folder of this workspace is a git repository, so there is no record.</p></template>
  </LoadState>
</template>

<style scoped>
.record__choices {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-bottom: 4px;
  padding-left: 2px;
}
.record__rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
.record__note {
  margin: 0;
  padding: 8px 10px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.record__more {
  margin: 6px 0 0 26px;
}
</style>
