<script setup lang="ts">
// The specs in a column for each status. A press on one opens it in the list, and Back returns.
import { computed } from 'vue';
import BoardColumn from '../board/BoardColumn.vue';
import BoardFrame from '../board/BoardFrame.vue';
import { useFolding } from '../board/folding';
import { folderNames } from '../lib/paths';
import ProjectInBar from '../projects/ProjectInBar.vue';
import { useProjectsStore } from '../projects/projects';
import { useSpecStore, type Spec } from '../stores/specs';
import EmptyPage from '../ui/EmptyPage.vue';
import LoadState from '../ui/LoadState.vue';
import { usePlanDisplay } from './display';
import { inColumns } from './groups';
import { useMarks } from './marks';
import SpecCard from './SpecCard.vue';
import { useSpecsLoad } from './specsLoad';

/** What is looked for. */
const words = defineModel<string>('words', { required: true });
const specs = useSpecStore();
const projects = useProjectsStore();
const { view } = usePlanDisplay();
const load = useSpecsLoad();

const { canFold, isFolded, turn } = useFolding('wallfacer-plan-folded');
const columns = computed(() => inColumns(specs.tree, { text: words.value, shows: projects.shows, order: view.value.order }).map((g) => ({ ...g, folded: isFolded(g.id) })));
const all = computed(() => columns.value.flatMap((g) => g.all));
const marks = useMarks(() => all.value, () => 'status', () => view.value.order);

const keyOf = ({ workspace, path }: Spec) => `${workspace}/${path}`;
const order = computed(() => columns.value.map((g) => g.shown.map(keyOf).join()).join('|'));

const names = computed(() => folderNames(specs.folders.map((f) => f.workspace)));
const tracks = computed(() => new Set(all.value.map((s) => s.spec.track)).size);
/** The folder of the workspace and the one under specs/, each where there are several. */
const placeOf = ({ workspace, spec }: Spec) => [specs.folders.length > 1 && names.value.get(workspace), tracks.value > 1 && spec.track].filter(Boolean).join(' / ');
</script>

<template>
  <main class="spec-columns under-bar" aria-label="Specs by status">
    <ProjectInBar class="spec-columns__line" />
    <LoadState :of="load" failed="The specs could not be loaded." :is-empty="() => specs.none">
      <p v-if="words.trim() && columns.every((g) => !g.shown.length)" class="spec-columns__line" role="status">
        No matches for “{{ words.trim() }}”. <button type="button" class="btn quiet" @click="words = ''">Clear</button>
      </p>
      <BoardFrame class="spec-columns__board" :columns="columns" :order="order" cards="spec">
        <BoardColumn v-for="g in columns" :key="g.id" :of="g" :filtered="!!words.trim()" :folded="g.folded" :can-fold="canFold" @fold="turn(g.id)">
          <SpecCard v-for="s in g.shown" :id="keyOf(s)" :key="keyOf(s)" :spec="s" :place="placeOf(s)" :marks="marks" />
        </BoardColumn>
      </BoardFrame>
      <template #empty><EmptyPage line="No specs yet" /></template>
    </LoadState>
  </main>
</template>

<style scoped>
.spec-columns {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  padding-top: var(--under-bar);
}
.spec-columns__line {
  margin: 0;
  padding: var(--sp-3) var(--sp-5) 0;
}
/* A spec says less than a task, and there are more states of it. */
.spec-columns__board {
  --least: 184px;
}
</style>
