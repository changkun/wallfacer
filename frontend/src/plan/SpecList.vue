<script setup lang="ts">
// The column with everything that can be opened in the plan: the prompts of
// tasks, and for each folder its roadmap and its specs.
import { computed, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import type { SpecStatus } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { plural } from '../lib/format';
import { folderNames } from '../lib/paths';
import { getStored, setStored } from '../lib/storage';
import { useProjectsStore } from '../projects/projects';
import { useSpecStore, type Spec, type SpecFolder } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import { useDispatch } from './dispatch';
import MissingHeaders from './MissingHeaders.vue';
import SpecTree from './SpecTree.vue';
import { SPEC_STATUS } from './specStatus';
import OutdatedSpecs from './OutdatedSpecs.vue';
import PlanViews from './PlanViews.vue';
import TaskPrompts from './TaskPrompts.vue';
import { between, nothingFor, rowsOf, wayTo, type TreeFilter, type TreeRow } from './tree';
import { useSpecLink } from './useSpecLink';

const emit = defineEmits<{ fold: [] }>();

const STATUS_KEY = 'wallfacer-spec-filter';
const OPEN_KEY = 'wallfacer-spec-expanded';
const OPTIONS: { value: TreeFilter['status']; label: string }[] = [
  { value: 'all', label: 'All specs' },
  { value: 'open', label: 'Open' },
  ...(Object.keys(SPEC_STATUS) as SpecStatus[]).map((value) => ({ value, label: SPEC_STATUS[value].label })),
];

const router = useRouter();
const specs = useSpecStore();
const projects = useProjectsStore();
const chat = useChatWindowStore();

function storedStatus(): TreeFilter['status'] {
  const kept = getStored(STATUS_KEY);
  return OPTIONS.find((o) => o.value === kept)?.value ?? 'all';
}
function storedOpen(): Set<string> {
  try { return new Set(JSON.parse(getStored(OPEN_KEY) ?? '[]') as string[]); } catch { return new Set(); }
}
const status = ref(storedStatus());
const text = ref('');
const opened = ref(storedOpen());
watch(status, (value) => setStored(STATUS_KEY, value));
watch(opened, (keys) => setStored(OPEN_KEY, JSON.stringify([...keys])));

const several = computed(() => specs.folders.length > 1);
const folderName = computed(() => folderNames(specs.folders.map((f) => f.workspace)));
const prefix = (folder: string) => (several.value ? folder : '');
/** Only the finished specs whose code has changed since are shown, whatever status was chosen. */
const outdated = ref(false);
watch(status, () => { outdated.value = false; });
const filter = computed<TreeFilter>(() => ({
  text: text.value, shows: projects.shows,
  ...(outdated.value ? { status: 'all', only: (spec) => !!specs.staleOf(spec) } : { status: status.value }),
}));
const lists = computed(() => specs.folders.map((folder) => ({ folder, rows: rowsOf(folder, filter.value, opened.value, prefix(folder.workspace)) })));
const nothing = computed(() => specs.tree.length > 0 && lists.value.every((l) => !l.rows.length));

function toggle(key: string) {
  const next = new Set(opened.value);
  if (!next.delete(key)) next.add(key);
  opened.value = next;
}

// The open spec is shown in the list, however it was opened.
const current = computed(() => (specs.focusedNode ? prefix(specs.focusedNode.workspace) + specs.focusedNode.path : ''));
watch(current, () => {
  const spec = specs.focusedNode;
  const folder = specs.folders.find((f) => f.workspace === spec?.workspace);
  if (!spec || !folder) return;
  const way = wayTo(folder, spec, prefix(folder.workspace));
  if (way.some((key) => !opened.value.has(key))) opened.value = new Set([...opened.value, ...way]);
}, { immediate: true });

const link = useSpecLink();
const isRoadmap = (folder: SpecFolder) => specs.focusedIndex?.workspace === folder.workspace;

const { dispatch, busy } = useDispatch();
const keys = ref<ReadonlySet<string>>(new Set());
const selected = computed(() => specs.tree.filter((s) => s.dispatchable && keys.value.has(prefix(s.workspace) + s.path)));
let last = '';
function select(rows: TreeRow[], row: TreeRow, range: boolean) {
  const next = new Set(keys.value);
  const on = !next.has(row.key);
  const chosen = range ? between(rows, last, row.key) : [];
  for (const spec of chosen.length ? chosen : [row.spec as Spec]) {
    const key = prefix(spec.workspace) + spec.path;
    if (on) next.add(key);
    else next.delete(key);
  }
  keys.value = next;
  last = row.key;
}
async function dispatchSelected() {
  if (await dispatch(selected.value)) keys.value = new Set();
}
</script>

<template>
  <aside class="list" aria-label="Specs">
    <div class="list__head">
      <div class="list__line">
        <PlanViews class="list__views" />
        <button type="button" class="icon-btn sm" title="Write a spec" aria-label="Write a spec" @click="chat.begin({ text: '/create ' })"><AppIcon name="add" :size="15" /></button>
        <button type="button" class="icon-btn sm list__fold" title="Hide the list" aria-label="Hide the list" @click="emit('fold')"><AppIcon name="chevron-left" :size="15" /></button>
      </div>
      <div class="list__line">
        <div class="list__search">
          <AppIcon name="search" :size="13" />
          <input v-model="text" type="text" aria-label="Find a spec" placeholder="Find a spec" autocomplete="off" @keydown.escape.prevent="text = ''">
          <button v-if="text" type="button" title="Clear the search" aria-label="Clear the search" @click="text = ''"><AppIcon name="close" :size="12" /></button>
        </div>
        <AppSelect v-model="status" class="list__status" small :options="OPTIONS" aria-label="Which specs are shown" />
      </div>
      <OutdatedSpecs v-model="outdated" />
      <MissingHeaders />
    </div>

    <div class="list__body">
      <TaskPrompts />
      <section v-for="{ folder, rows } in lists" :key="folder.workspace" class="list__folder">
        <h2 v-if="several" :title="folder.workspace"><AppIcon name="folder" :size="13" /> {{ folderName.get(folder.workspace) }}</h2>
        <button
          v-if="folder.roadmap" type="button" class="list__roadmap" :class="{ 'is-current': isRoadmap(folder) }"
          :aria-current="isRoadmap(folder) ? 'page' : undefined" @click="router.push(link(folder.roadmap.path, folder.workspace))"
        ><AppIcon name="docs" :size="12" /> Roadmap</button>
        <SpecTree
          v-if="rows.length" :label="several ? `Specs of ${folderName.get(folder.workspace)}` : 'Specs'" :rows="rows" :progress="folder.progress" :stale-of="specs.staleOf"
          :current="current" :selected="keys" @open="(s) => router.push(link(s.path, s.workspace))" @toggle="toggle" @select="(row, range) => select(rows, row, range)"
        />
      </section>
      <p v-if="!specs.tree.length" class="list__none">No specs yet.</p>
      <p v-else-if="nothing" class="list__none">{{ nothingFor(filter) }}</p>
    </div>

    <div v-if="selected.length" class="list__foot">
      <button type="button" class="btn sm" :disabled="busy()" @click="dispatchSelected">{{ busy() ? 'Dispatching…' : `Dispatch ${plural(selected.length, 'spec')}` }}</button>
      <button type="button" class="btn quiet" @click="keys = new Set()">Clear</button>
    </div>
  </aside>
</template>

<style scoped>
.list {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding-top: var(--under-bar);
  background: var(--bg-sunk);
}
.list__head {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px;
  border-bottom: 1px solid var(--rule);
}
.list__line {
  display: flex;
  align-items: center;
  gap: 8px;
}
.list__search {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  height: var(--h-control);
  padding: 0 8px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-sm);
  background: var(--bg-card);
  color: var(--ink-3);
}
.list__search:focus-within {
  border-color: var(--ink-4);
}
.list__search input {
  flex: 1;
  min-width: 0;
  padding: 0;
  border: none;
  outline: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
}
.list__search button {
  display: inline-flex;
  padding: 2px;
  border: none;
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
.list__views {
  margin-right: auto;
}
.list__status {
  flex: none;
  max-width: 45%;
}
.list__body {
  flex: 1;
  min-height: 0;
  padding: 8px 8px 24px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.list__folder {
  padding-top: 6px;
}
.list__folder h2 {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 8px 0 4px;
  padding: 0 8px 0 9px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.list__roadmap {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  min-height: 28px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-weight: var(--fw-medium);
  text-align: left;
  cursor: pointer;
}
.list__roadmap:hover {
  background: var(--bg-hover);
}
.list__roadmap.is-current {
  background: var(--bg-active);
}
.list__roadmap svg {
  color: var(--ink-3);
}
.list__none {
  margin: 0;
  padding: 10px 8px;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
.list__foot {
  display: flex;
  gap: 6px;
  padding: 10px;
  border-top: 1px solid var(--rule);
}
.list__foot .btn:first-child {
  flex: 1;
}
/* One pane at a time: the list is the page then, and is not hidden. */
@media (max-width: 900px) {
  .list__fold {
    display: none;
  }
  .list__search input {
    font-size: 16px;
  }
}
</style>
