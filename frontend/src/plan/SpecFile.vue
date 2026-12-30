<script setup lang="ts">
// Where the file of a spec is, which a press opens in the editor.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { fileLink } from '../lib/links';
import { inFolder } from '../lib/paths';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import CopyButton from '../ui/CopyButton.vue';
import { shortened } from './specPath';

const props = defineProps<{ path: string; folder: string; archived?: boolean }>();
const workspace = useOpenWorkspaceStore();

const file = computed(() => workspace.fileOf(props.folder, props.path, props.archived));
const kept = computed(() => workspace.inApp(file.value));
const place = computed(() => kept.value?.label ?? inFolder(file.value, props.folder)?.label ?? props.path);
</script>

<template>
  <span v-if="kept">In the app</span>
  <span class="spec-file">
    <RouterLink class="link" :to="fileLink(file)" :title="t('Open {0}', place)">{{ shortened(place, 60) }}</RouterLink>
    <CopyButton :text="kept ? file : place" label="Copy the path" />
  </span>
</template>

<style scoped>
.spec-file {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  color: var(--ink-3);
  overflow-wrap: anywhere;
}
.link {
  display: inline-flex;
  align-items: center;
  min-height: var(--touch);
}
</style>
