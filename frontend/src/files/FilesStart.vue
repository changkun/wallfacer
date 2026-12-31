<script setup lang="ts">
// The page before a file is open: what tasks changed last, and, where the files are in no list
// beside it, the folders.
import { computed } from 'vue';
import { folderLink } from '../lib/links';
import LoadState from '../ui/LoadState.vue';
import { useWhileSeen } from '../ui/whileSeen';
import CodeComments from './CodeComments.vue';
import { useEditorTabsStore } from './editorTabs';
import EntryRow from './EntryRow.vue';
import { useFileTreeStore } from './fileTree';
import FolderContent from './FolderContent.vue';
import { useTouchedStore } from './touched';
import TouchedFiles from './TouchedFiles.vue';

const props = defineProps<{ /** The folders are in no list beside it. */ folders: boolean }>();
const touched = useTouchedStore();
const tree = useFileTreeStore();
const tabs = useEditorTabsStore();

const TOUCHED_EVERY_MS = 15_000;
useWhileSeen(touched.list.reload, TOUCHED_EVERY_MS);

/** What is below the changes comes with them, so that it does not move. */
const ready = computed(() => touched.list.data.value !== undefined || !!touched.list.error.value);
/** Where no tab shows it. */
const unsaved = computed(() => (props.folders ? tabs.tabs.filter((tab) => tabs.isDirty(tab.path)) : []));
</script>

<template>
  <div class="files-start">
    <section v-if="unsaved.length" aria-labelledby="files-unsaved">
      <h2 id="files-unsaved">Not saved</h2>
      <EntryRow v-for="tab in unsaved" :key="tab.path" :name="tabs.labelFor(tab)" @click="tabs.activeId = tab.path" />
    </section>
    <LoadState :of="touched.list" failed="The changes of tasks could not be loaded." :lines="8" :is-empty="() => !touched.works.length">
      <template #empty><p v-if="!folders" class="files-start__none">What tasks change appears here.</p></template>
      <TouchedFiles />
    </LoadState>
    <template v-if="ready">
      <section v-if="folders && tree.roots.length" aria-labelledby="files-folders">
        <h2 id="files-folders">{{ tree.roots.length > 1 ? t('Folders') : t('All files') }}</h2>
        <FolderContent v-if="tree.roots.length === 1" :of="tree.roots[0]" />
        <template v-else><EntryRow v-for="root in tree.roots" :key="root.id" :name="root.name" :to="folderLink(root.path)" /></template>
      </section>
      <CodeComments v-if="folders" />
    </template>
  </div>
</template>

<style scoped>
.files-start {
  display: flex;
  flex-direction: column;
  gap: 32px;
  flex: 1;
  box-sizing: border-box;
  width: 100%;
  max-width: 816px;
  min-height: 0;
  margin: 0 auto;
  padding: 20px 28px calc(28px + var(--foot-room));
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.files-start > * {
  flex: none;
}
.files-start :deep(h2) {
  margin: 0 0 8px;
  color: var(--ink);
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.files-start__none {
  margin: auto;
  color: var(--ink-3);
}
/* Its rows stand at the edge of the others here. */
.files-start > :deep(.panel-section) {
  max-height: none;
  margin: 0 -8px;
  padding: 0;
}
@media (max-width: 900px) {
  .files-start {
    gap: 24px;
    padding: 14px 14px calc(20px + var(--foot-room));
  }
}
</style>
