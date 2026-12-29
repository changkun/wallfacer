<script setup lang="ts">
// The plan: what is written down to be built, as a list with the open spec beside it or as a
// map of what depends on what. Both follow the files of the specs.
import { onMounted, watch } from 'vue';
import type { SpecTree } from '../api/types';
import { useSse } from '../lib/useSse';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import MapPage from './map/MapPage.vue';
import { usePlanView } from './planView';
import PlanViews from './PlanViews.vue';
import SpecsView from './SpecsView.vue';

const workspace = useOpenWorkspaceStore();
const specs = useSpecStore();
const view = usePlanView();

useSse({ url: () => inWorkspace('/specs/stream'), listeners: { snapshot: (data) => specs.applyTree(data as SpecTree) } });
onMounted(() => { void specs.fetchTree(); });
watch(() => workspace.foldersKey, (_now, before) => { if (before) void specs.fetchTree(); });
</script>

<template>
  <PlanViews />
  <MapPage v-if="view === 'map'" />
  <SpecsView v-else />
</template>
