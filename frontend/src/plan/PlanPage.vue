<script setup lang="ts">
// The plan: what is written down to be built, as a list with the open spec beside it or as a
// map of what depends on what. Both follow the files of the specs.
import { computed, onMounted, ref, watch } from 'vue';
import type { SpecTree } from '../api/types';
import { useSse } from '../lib/useSse';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { usePlanDisplay } from './display';
import MapPage from './map/MapPage.vue';
import PlanActions from './PlanActions.vue';
import SpecsView from './SpecsView.vue';
import { useWholeAddress } from './usePlanAddress';

const workspace = useOpenWorkspaceStore();
const specs = useSpecStore();
const tasks = useTaskStore();
const { view } = usePlanDisplay();
useWholeAddress(() => view.value.layout);
/** Neither the list nor the map has anything: then the page is how to begin, and nothing else. */
const nothing = computed(() => specs.none && tasks.loaded && !tasks.tasks.length && !specs.focusedTaskId);
const onMap = computed(() => view.value.layout === 'map' && !nothing.value);
const words = ref('');

useSse({ url: () => inWorkspace('/specs/stream'), listeners: { snapshot: (data) => specs.applyTree(data as SpecTree) } });
onMounted(() => { void specs.fetchTree(); });
watch(() => workspace.foldersKey, (_now, before) => { if (before) void specs.fetchTree(); });
</script>

<template>
  <PlanActions v-model:words="words" :on-map="onMap" :nothing="nothing" />
  <MapPage v-if="onMap" v-model:words="words" :archived="view.archived" />
  <SpecsView v-else :nothing="nothing" />
</template>
