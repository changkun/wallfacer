<script setup lang="ts">
// The files and artifacts whose name has the words, the best first. The first opens with Enter in the field above.
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { t } from '../i18n';
import { artifactLink } from '../lib/links';
import { basename } from '../lib/paths';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import EntryRow from './EntryRow.vue';
import { bestNames, loadFileNames, placesOf } from './fileNames';
import { usePagesStore } from './pages';

const props = defineProps<{ words: string }>();
const emit = defineEmits<{ choose: [folder: string, path: string] }>();
const router = useRouter();
const workspace = useOpenWorkspaceStore();
const pages = usePagesStore();
if (!pages.list.loading.value) void pages.list.reload();
const names = useResource(loadFileNames, { forgetOn: [() => workspace.foldersKey] });
const folderOf = (name: string) => name.slice(0, name.lastIndexOf('/'));
const found = computed(() => [...new Set(bestNames([...pages.names, ...names.data.value ?? []], props.words))].flatMap((name) => placesOf(name, workspace.openable).map((at) => ({
  ...at, name: basename(name), fact: at.folder === workspace.pagesFolder ? t('Artifacts') : folderOf(name),
}))));

type Found = typeof found.value[number];
/** An artifact has a page of its own. */
function choose({ folder, path }: Found) {
  if (folder === workspace.pagesFolder) void router.push(artifactLink(path));
  else emit('choose', folder, path);
}
defineExpose({ chooseFirst: () => { const [first] = found.value; if (first) choose(first); } });
</script>

<template>
  <section class="found-files" aria-label="Search results">
    <LoadState :of="names" failed="The files could not be loaded." :is-empty="() => !found.length">
      <template #empty><p class="found-files__none">No matching files.</p></template>
      <template #default><EntryRow v-for="f in found" :key="f.path" :name="f.name" :fact="f.fact" :title="f.path" @click="choose(f)" /></template>
    </LoadState>
  </section>
</template>

<style scoped>
.found-files {
  --out: 8px;
  padding: 0 16px 12px;
}
.found-files__none {
  margin: 0;
  padding: 4px 0;
  color: var(--ink-3);
}
</style>
