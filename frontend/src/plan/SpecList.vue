<script setup lang="ts">
// The column with everything that can be opened in the plan: the prompts of
// tasks, and for each folder its roadmap and its specs.
import { computed, ref } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import { choicesIn } from '../lib/display';
import { plural } from '../lib/format';
import { folderNames } from '../lib/paths';
import { NEXT } from '../lib/links';
import ProjectInBar from '../projects/ProjectInBar.vue';
import { useSpecStore, type Spec, type SpecFolder } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import SearchField from '../ui/SearchField.vue';
import { useDispatch } from './dispatch';
import { usePlanDisplay } from './display';
import MissingHeaders from './MissingHeaders.vue';
import SpecTree from './SpecTree.vue';
import OutdatedSpecs from './OutdatedSpecs.vue';
import TaskPrompts from './TaskPrompts.vue';
import { between, nothingFor, type TreeRow } from './tree';
import { useSpecLink } from './useSpecLink';
import { useSpecRows, type Section } from './useSpecRows';
import { STATUSES } from './view';

/** What is looked for. */
const text = defineModel<string>('words', { required: true });
const emit = defineEmits<{ fold: [] }>();

const router = useRouter();
const specs = useSpecStore();
const { view, change } = usePlanDisplay();

const outdated = ref(false);
const { several, sections, marks, filter, current, keyOf, turn } = useSpecRows(text, outdated);
const nothing = computed(() => specs.tree.length > 0 && sections.value.every((s) => !s.rows.length));
const folderName = computed(() => folderNames(specs.folders.map((f) => f.workspace)));
/** The folder of a section, where there are others. */
const nameOf = ({ folders }: Section) => (several.value && folders.length === 1 ? folderName.value.get(folders[0].workspace)! : '');
const link = useSpecLink();
const isRoadmap = (folder: SpecFolder) => specs.focusedIndex?.workspace === folder.workspace;

const { dispatch, busy } = useDispatch();
const keys = ref<ReadonlySet<string>>(new Set());
const selected = computed(() => specs.tree.filter((s) => s.dispatchable && keys.value.has(keyOf(s))));
let last = '';
function select(rows: TreeRow[], row: TreeRow, range: boolean) {
  const next = new Set(keys.value);
  const on = !next.has(row.key);
  const chosen = range ? between(rows, last, row.key) : [];
  for (const spec of chosen.length ? chosen : [row.spec as Spec]) {
    if (on) next.add(keyOf(spec));
    else next.delete(keyOf(spec));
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
    <ProjectInBar />
    <div v-if="!specs.none" class="list__head">
      <div class="list__line">
        <SearchField v-model="text" label="Find a spec" />
        <AppSelect :model-value="view.status" :options="choicesIn(STATUSES)" aria-label="Status" title="Status" small @update:model-value="change({ status: $event })" />
        <button type="button" class="icon-btn sm list__fold" title="Hide list" aria-label="Hide list" @click="emit('fold')"><AppIcon name="chevron-left" :size="15" /></button>
      </div>
      <RouterLink class="list__next" :to="NEXT">Next steps <AppIcon name="chevron-right" :size="13" /></RouterLink>
      <OutdatedSpecs v-model="outdated" />
      <MissingHeaders />
    </div>

    <div class="list__body">
      <TaskPrompts />
      <section v-for="section in sections" :key="nameOf(section)" class="list__folder">
        <h2 v-if="nameOf(section)" :title="section.folders[0].workspace"><AppIcon name="folder" :size="13" /> {{ nameOf(section) }}</h2>
        <template v-for="folder in section.folders" :key="folder.workspace">
          <button
            v-if="folder.roadmap" type="button" class="list__roadmap" :class="{ 'is-current': isRoadmap(folder) }"
            :aria-current="isRoadmap(folder) ? 'page' : undefined" @click="router.push(link(folder.roadmap.path, folder.workspace))"
          ><AppIcon name="docs" :size="12" /> Roadmap <small v-if="section.folders.length > 1">{{ folderName.get(folder.workspace) }}</small></button>
        </template>
        <SpecTree
          v-if="section.rows.length" :label="nameOf(section) ? `Specs of ${nameOf(section)}` : 'Specs'" :rows="section.rows" :shown="marks" :current="current" :selected="keys"
          @open="(s) => router.push(link(s.path, s.workspace))" @toggle="turn" @select="(row, range) => select(section.rows, row, range)"
        />
      </section>
      <p v-if="specs.loaded && !specs.none && !specs.tree.length" class="list__none">No specs yet.</p>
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
  gap: 6px;
}
.list__body {
  flex: 1;
  min-height: 0;
  padding: 8px 8px calc(24px + var(--foot-room));
  scroll-padding-bottom: var(--foot-room);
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
  min-height: max(28px, var(--touch));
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
.list__roadmap svg,
.list__roadmap small {
  color: var(--ink-3);
}
.list__roadmap small {
  font-size: var(--fs-sm);
  font-weight: 400;
}
.list__next {
  display: none;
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
  padding: 10px 10px calc(10px + var(--foot-room));
  border-top: 1px solid var(--rule);
}
.list__foot .btn:first-child {
  flex: 1;
}
@media (pointer: coarse) {
  .list__roadmap {
    min-height: max(36px, var(--touch));
  }
}
/* One pane at a time: the list is the page then, and is not hidden. */
@media (max-width: 900px) {
  .list__fold {
    display: none;
  }
  /* On a wide screen it stands beside the list. */
  .list__next {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 40px;
    padding: 0 10px;
    border: 1px solid var(--rule-2);
    border-radius: var(--r-sm);
    background: var(--bg-card);
    color: var(--ink);
    font-size: var(--fs-base);
    font-weight: var(--fw-medium);
    text-decoration: none;
  }
  .list__next svg {
    color: var(--ink-3);
  }
}
</style>
