<script setup lang="ts">
// What came onto the branch of a repository, by the release that has it: who accepted it, and
// what had looked at it before. Git has it, so it is there for whoever has the repository,
// also for work that was done on another computer.
import { computed, ref, watch } from 'vue';
import type { RecordOnly, RecordPage as Page } from '../api/types.gen';
import { date } from '../lib/format';
import { useNow } from '../lib/useNow';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import ActivityRow from './ActivityRow.vue';
import { releases } from './answer';
import type { Repository } from './facts';
import { NONE_FOUND, ONLY, type Change } from './record';

const props = defineProps<{ repository: Repository }>();
const now = useNow();
const only = ref<RecordOnly | ''>('');

const read = (from: string, signal?: AbortSignal) => call('GET /shipping/record', { query: { folder: props.repository.folder, from, only: only.value }, signal });
const first = useResource((signal) => read('', signal), { forgetOn: [() => props.repository.folder, only] });
const older = ref<Page[]>([]);
watch(first.data, () => { older.value = []; });
const pages = computed(() => [...(first.data.value ? [first.data.value] : []), ...older.value]);
const next = computed(() => pages.value.at(-1)?.next ?? '');
const more = useAction(async (from: string) => {
  const page = await read(from);
  if (next.value === from) older.value = [...older.value, page]; // nothing else was chosen meanwhile
}, { failed: 'The rest could not be loaded.' });

/** The changes under the release that has them, those of none first. */
const groups = computed(() => {
  const list: { release: string; at?: string; changes: Change[] }[] = [];
  for (const change of pages.value.flatMap((p) => p.changes)) {
    if (list.at(-1)?.release !== change.release) list.push({ release: change.release, at: props.repository.releases.find((r) => r.tag === change.release)?.at, changes: [] });
    list.at(-1)!.changes.push(change);
  }
  return list;
});

const open = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const recorded = computed(() => open.state?.workspace.recorded ?? true);
const keeping = useAction(() => workspaces.update(open.id, { recorded: true }), { failed: 'The change was not saved.', done: 'From now on, commits name who accepted the changes' });
</script>

<template>
  <div class="activity__head">
    <p v-if="!recorded">
      Commits do not name who accepted them.
      <button type="button" class="btn quiet" :disabled="keeping.busy()" title="Everybody who can read the repository sees the name" @click="keeping.run()">Turn on</button>
    </p>
    <AppSelect v-model="only" class="activity__only" small aria-label="Changes" :options="ONLY" />
  </div>
  <LoadState :of="first" failed="The activity could not be loaded.">
    <section v-for="(group, i) in groups" :key="`${group.release} ${i}`" class="activity__group" :aria-label="group.release || 'Not released'">
      <h2 v-if="releases(repository)">
        <template v-if="group.release"><AppIcon name="tag" :size="14" />{{ group.release }}<span v-if="group.at">{{ date(group.at, now) }}</span></template>
        <template v-else>Not released</template>
      </h2>
      <ul><ActivityRow v-for="change in group.changes" :key="change.commit" :change="change" :folder="repository.folder" :url="repository.url" /></ul>
    </section>
    <p v-if="!groups.length" class="activity__none">{{ next ? 'None among the newest changes.' : NONE_FOUND[only] }}</p>
    <button v-if="next" type="button" class="btn quiet at-edge" :disabled="more.busy()" @click="more.run(next)">Show more</button>
  </LoadState>
</template>

<style scoped>
/* Over the first heading, at the end of its line. */
.activity__head {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 10px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.activity__head p {
  margin: 0;
}
.activity__only {
  margin-left: auto;
}
.activity__group {
  margin-bottom: 18px;
}
.activity__group h2 {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0 0 4px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.activity__group h2 > svg {
  color: var(--hue-1);
}
.activity__group h2 > span {
  color: var(--ink-3);
  font-weight: 400;
}
.activity__group ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.activity__none {
  color: var(--ink-3);
  font-size: var(--fs-base);
}
</style>
