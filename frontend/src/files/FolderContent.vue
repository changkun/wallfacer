<script setup lang="ts">
// What is in one folder, where the page has no tree beside it: a folder leads to its own page,
// and a file opens. Something new gets its name in the first row.
import { computed, onBeforeUnmount, watch } from 'vue';
import { folderLink } from '../lib/links';
import AppIcon from '../ui/AppIcon.vue';
import LoadingLines from '../ui/LoadingLines.vue';
import RenameField from '../ui/RenameField.vue';
import { useEditorTabsStore } from './editorTabs';
import { useEntries } from './entries';
import EntryRow from './EntryRow.vue';
import { useFileTreeStore, type Entry } from './fileTree';
import { useFolderChanges } from './folderChanges';

const props = defineProps<{ of: Entry }>();
const tree = useFileTreeStore();
const tabs = useEditorTabsStore();
const { make } = useEntries();

const load = () => tree.load(props.of.root, props.of.path);
watch(() => props.of.id, load, { immediate: true });
useFolderChanges(() => [props.of.path], () => { void load(); });
const content = computed(() => tree.contentOf(props.of));

const making = computed(() => (tree.naming?.row === props.of.id ? tree.naming.make : undefined));
const done = () => { tree.naming = null; };
onBeforeUnmount(done);
async function named(name: string) {
  const type = making.value!;
  const path = await make(type, props.of.root, props.of.path, name);
  done();
  if (type === 'file') tabs.openFile(props.of.root, path, { keep: true, focus: true });
}
</script>

<template>
  <div class="folder-content">
    <div v-if="making" class="folder-content__new">
      <AppIcon :name="making === 'dir' ? 'folder' : 'file'" :size="14" />
      <RenameField
        name="" :label="making === 'dir' ? t('Folder name') : t('File name')" :failed="making === 'dir' ? t('The folder was not created.') : t('The file was not created.')"
        :rename="named" @done="done"
      />
    </div>
    <p v-if="content.problem" class="folder-content__note" role="alert">
      The folder could not be opened. {{ content.problem }}
      <button type="button" class="btn quiet" @click="load">Retry</button>
    </p>
    <LoadingLines v-else-if="!content.entries" :lines="6" />
    <p v-else-if="!content.entries.length && !making" class="folder-content__note">Empty</p>
    <EntryRow
      v-for="entry in content.entries" :key="entry.id" :name="entry.name" :to="entry.isFolder ? folderLink(entry.path) : undefined" :edited="tabs.isDirty(entry.path)"
      @click="entry.isFolder || tabs.openFile(entry.root, entry.path)"
    />
  </div>
</template>

<style scoped>
.folder-content__new {
  display: flex;
  align-items: flex-start;
  gap: 10px;
}
.folder-content__new > svg {
  flex: none;
  margin-top: calc((max(28px, var(--touch)) - 14px) / 2);
  color: var(--ink-3);
}
.folder-content__note {
  margin: 0;
  padding: 8px 0;
  color: var(--ink-3);
}
.folder-content__note[role='alert'] {
  color: var(--err-ink);
}
</style>
