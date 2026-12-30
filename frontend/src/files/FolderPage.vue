<script setup lang="ts">
// A folder as a page of its own, where there is no tree: its name and what can be done with it
// are in the bar.
import { ref } from 'vue';
import BarMenu from '../ui/BarMenu.vue';
import InBar from '../ui/InBar.vue';
import { CHANGE, useEntries } from './entries';
import EntryName from './EntryName.vue';
import type { Entry } from './fileTree';
import FolderContent from './FolderContent.vue';

const props = defineProps<{ of: Entry }>();
const emit = defineEmits<{ renamed: [path: string]; gone: [] }>();
const entries = useEntries();
const name = ref<InstanceType<typeof EntryName> | null>(null);
async function pick(what: 'rename' | 'delete') {
  if (what === 'rename') name.value?.rename();
  else if (await entries.remove(props.of)) emit('gone');
}
</script>

<template>
  <EntryName ref="name" :of="of" @renamed="emit('renamed', $event)" />
  <InBar v-if="of.path !== of.root" place="tools">
    <BarMenu :items="[...CHANGE]" :label="t('More for “{0}”', of.name)" :disabled="entries.deleting.busy(of.id)" @select="pick" />
  </InBar>
  <div class="folder-page"><FolderContent :of="of" /></div>
</template>

<style scoped>
.folder-page {
  flex: 1;
  min-height: 0;
  padding: 8px 16px calc(20px + var(--foot-room));
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
</style>
