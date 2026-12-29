<script setup lang="ts">
// The plan: what is written down to be built, as a list with the open spec beside it, in columns
// by status, or as a map of what depends on what. All follow the files of the specs.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import type { SpecTree } from '../api/types';
import { taskIn } from '../lib/links';
import { useSse } from '../lib/useSse';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { usePlanDisplay } from './display';
import MapPage from './map/MapPage.vue';
import { useOutdatedCheck } from './outdated';
import PlanActions from './PlanActions.vue';
import SpecColumns from './SpecColumns.vue';
import SpecsView from './SpecsView.vue';
import { useWholeAddress } from './usePlanAddress';

const route = useRoute();
const workspace = useOpenWorkspaceStore();
const specs = useSpecStore();
const tasks = useTaskStore();
const { view, change } = usePlanDisplay();
useWholeAddress(() => view.value.layout);
useOutdatedCheck();
/** No layout has anything: then the page is how to begin, and nothing else. */
const nothing = computed(() => specs.none && tasks.loaded && !tasks.tasks.length && !specs.focusedTaskId);
const layout = computed(() => (nothing.value ? 'list' : view.value.layout));
/** What is looked for, in each layout. */
const words = ref('');

useSse({ url: () => inWorkspace('/specs/stream'), listeners: { snapshot: (data) => specs.applyTree(data as SpecTree) } });
onMounted(() => { void specs.fetchTree(); });
watch(() => workspace.foldersKey, (_now, before) => { if (before) void specs.fetchTree(); });
</script>

<template>
  <PlanActions v-if="!taskIn(route)" v-model:words="words" :layout="layout" :nothing="nothing" />
  <MapPage v-if="layout === 'map'" v-model:words="words" :archived="view.archived" @update:archived="change({ archived: $event })" />
  <SpecColumns v-else-if="layout === 'columns'" v-model:words="words" />
  <SpecsView v-else v-model:words="words" :nothing="nothing" />
</template>
