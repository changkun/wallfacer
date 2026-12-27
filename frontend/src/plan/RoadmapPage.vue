<script setup lang="ts">
// The roadmap of a folder, its specs/README.md. Mounted for one at a time.
import type { SpecIndex } from '../api/types';
import { folderNames } from '../lib/paths';
import { useSpecStore } from '../stores/specs';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import ReadingView from './ReadingView.vue';
import { specText } from './specText';
import { useSpecFile } from './useSpecFile';

const props = defineProps<{ roadmap: SpecIndex }>();
const specs = useSpecStore();
const file = useSpecFile(props.roadmap.workspace, props.roadmap.path);
</script>

<template>
  <PageFrame :title="roadmap.title || 'Roadmap'" :description="specs.folders.length > 1 ? `Roadmap of ${folderNames(specs.folders.map((f) => f.workspace)).get(roadmap.workspace)}` : undefined" width="full" class="roadmap">
    <LoadState :of="file" failed="The roadmap could not be opened.">
      <template #default="{ value }"><ReadingView :text="specText(value).body" :path="roadmap.path" :folder="roadmap.workspace" :above="specText(value).above" /></template>
    </LoadState>
  </PageFrame>
</template>

<style scoped>
.roadmap {
  max-width: 1160px;
}
</style>
