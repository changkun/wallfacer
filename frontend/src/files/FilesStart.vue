<script setup lang="ts">
// The page before a file is open: the pages that agents have made, what tasks changed last,
// and, where the files are in no list beside it, the folders.
import { computed } from 'vue';
import { folderLink } from '../lib/links';
import LoadingLines from '../ui/LoadingLines.vue';
import LoadState from '../ui/LoadState.vue';
import { useWhileSeen } from '../ui/whileSeen';
import CodeComments from './CodeComments.vue';
import { useEditorTabsStore } from './editorTabs';
import EntryRow from './EntryRow.vue';
import { useFileTreeStore } from './fileTree';
import FolderContent from './FolderContent.vue';
import PageCards from './PageCards.vue';
import { usePagesStore } from './pages';
import { useTouchedStore } from './touched';
import TouchedFiles from './TouchedFiles.vue';

const props = defineProps<{ /** The folders are in no list beside it. */ folders: boolean }>();
const pages = usePagesStore();
const touched = useTouchedStore();
const tree = useFileTreeStore();
const tabs = useEditorTabsStore();

const TOUCHED_EVERY_MS = 15_000;
useWhileSeen(touched.list.reload, TOUCHED_EVERY_MS);

/** Both are shown at once, so that the second does not move when the first is here. */
const ready = computed(() => [pages.list, touched.list].every((of) => of.data.value !== undefined || of.error.value));
const nothing = computed(() => !!pages.list.data.value && !!touched.list.data.value && !pages.pages.length && !touched.works.length);
/** Where no tab shows it. */
const unsaved = computed(() => (props.folders ? tabs.tabs.filter((tab) => tabs.isDirty(tab.path)) : []));
</script>

<template>
  <div class="files-start">
    <section v-if="unsaved.length" aria-labelledby="files-unsaved">
      <h2 id="files-unsaved">Not saved</h2>
      <EntryRow v-for="tab in unsaved" :key="tab.path" :name="tabs.labelFor(tab)" @click="tabs.activeId = tab.path" />
    </section>
    <LoadingLines v-if="!ready" :lines="8" />
    <template v-else>
      <LoadState :of="pages.list" failed="The pages could not be loaded." :is-empty="() => !pages.pages.length"><PageCards /></LoadState>
      <LoadState :of="touched.list" failed="The changes of tasks could not be loaded." :is-empty="() => !touched.works.length"><TouchedFiles /></LoadState>
      <p v-if="nothing && !folders" class="files-start__none">What agents make and change appears here.</p>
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
