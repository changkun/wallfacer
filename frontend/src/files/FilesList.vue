<script setup lang="ts">
// The list at the side of the page: the files of every folder, and the comments on code. Words
// in the field above show the files that have them in their name.
import { ref, watch } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import SearchField from '../ui/SearchField.vue';
import CodeComments from './CodeComments.vue';
import { useEditorTabsStore } from './editorTabs';
import { useFileTreeStore } from './fileTree';
import FileTree from './FileTree.vue';
import FoundFiles from './FoundFiles.vue';

const emit = defineEmits<{ fold: [] }>();
const tabs = useEditorTabsStore();
const words = ref('');
// A name is written in the list of all files.
const tree = useFileTreeStore();
watch(() => tree.naming, (naming) => { if (naming) words.value = ''; });
const found = ref<InstanceType<typeof FoundFiles> | null>(null);
</script>

<template>
  <aside class="files-list" aria-label="Files">
    <div class="files-list__head">
      <SearchField v-model="words" label="Find a file" @enter="found?.chooseFirst()" />
      <button type="button" class="icon-btn sm" title="Hide list" aria-label="Hide list" @click="emit('fold')"><AppIcon name="chevron-left" :size="15" /></button>
    </div>
    <div class="files-list__body">
      <FoundFiles v-if="words.trim()" ref="found" :words="words.trim()" @choose="tabs.openFile" />
      <!-- It stays, with the place in it, while something is looked for. -->
      <FileTree v-show="!words.trim()" />
    </div>
    <CodeComments />
  </aside>
</template>

<style scoped>
.files-list {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  min-height: 0;
  padding-top: var(--under-bar);
  background: var(--bg-sunk);
}
/* The list goes on under the bar at the foot, or the comments do, which stay below it. */
.files-list > :deep(:last-child) {
  padding-bottom: calc(8px + var(--foot-room));
}
.files-list__head {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px;
}
.files-list__body {
  flex: 1;
  min-height: 0;
  scroll-padding-bottom: var(--foot-room);
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
</style>
