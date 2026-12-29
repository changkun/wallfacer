<script setup lang="ts">
// The roadmap of a folder, its specs/README.md. Mounted for one at a time.
import { computed } from 'vue';
import type { SpecIndex } from '../api/types';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import ReadingView from './ReadingView.vue';
import { specText } from './specText';
import { useSpecFile } from './useSpecFile';

const props = defineProps<{ roadmap: SpecIndex }>();
const folder = computed(() => useOpenWorkspaceStore().folderName(props.roadmap.workspace));
const file = useSpecFile(props.roadmap.workspace, props.roadmap.path);
</script>

<template>
  <PageFrame :title="roadmap.title || 'Roadmap'" :description="folder ? `Roadmap of ${folder}` : undefined" width="full" class="roadmap">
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
