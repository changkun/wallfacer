<script setup lang="ts">
// The files whose name has the words, the best first. The first opens with Enter in the field above.
import { computed } from 'vue';
import { basename } from '../lib/paths';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { bestNames, loadFileNames, placesOf } from './fileNames';
import { usePagesStore } from './pages';
import PanelRow from './PanelRow.vue';

const props = defineProps<{ words: string }>();
const emit = defineEmits<{ choose: [folder: string, path: string] }>();
const workspace = useOpenWorkspaceStore();
const pages = usePagesStore();
const names = useResource(loadFileNames, { forgetOn: [() => workspace.foldersKey] });
const found = computed(() => [...new Set(bestNames([...pages.names, ...names.data.value ?? []], props.words))].flatMap((name) => placesOf(name, workspace.openable).map((at) => ({ ...at, name }))));
const folderOf = (name: string) => name.slice(0, name.lastIndexOf('/'));

defineExpose({ chooseFirst: () => { const [first] = found.value; if (first) emit('choose', first.folder, first.path); } });
</script>

<template>
  <section class="found-files" aria-label="Files found">
    <LoadState :of="names" failed="The files could not be loaded." :is-empty="() => !found.length">
      <template #empty><p class="found-files__none">No file has this in its name.</p></template>
      <template #default><PanelRow v-for="f in found" :key="f.path" :name="basename(f.name)" :facts="folderOf(f.name)" :more="f.path" @click="emit('choose', f.folder, f.path)" /></template>
    </LoadState>
  </section>
</template>

<style scoped>
.found-files {
  padding: 6px;
}
.found-files__none {
  margin: 0;
  padding: 4px 8px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
</style>
