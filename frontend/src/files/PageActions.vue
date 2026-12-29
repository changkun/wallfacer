<script setup lang="ts">
// What can be done with a page as a whole.
import type { PageFile } from '../api/types';
import { basename } from '../lib/paths';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useDialogStore } from '../ui/dialog';
import { useEditorTabsStore } from './editorTabs';
import { usePagesStore } from './pages';

const props = defineProps<{ of: PageFile }>();
const pages = usePagesStore();
const tabs = useEditorTabsStore();
const dialog = useDialogStore();

const deleting = useAction(async (page: PageFile) => {
  await call('DELETE /pages', { query: { path: page.path } });
  tabs.drop(pages.pathOf(page));
  await pages.list.reload();
}, { failed: 'The page was not deleted.' });
async function remove() {
  const page = props.of;
  const sure = await dialog.confirm({
    title: 'Delete this page?', message: `“${pages.nameOf(page)}” is deleted. This cannot be undone.`, confirmLabel: 'Delete page', danger: true,
  });
  if (sure) void deleting.run(page);
}
</script>

<template>
  <div class="page-actions">
    <a class="icon-btn sm" :href="of.url" target="_blank" rel="noopener" title="Open in a new tab" aria-label="Open in a new tab"><AppIcon name="external" :size="14" /></a>
    <a class="icon-btn sm" :href="of.url" :download="basename(of.path)" title="Download" aria-label="Download"><AppIcon name="download" :size="14" /></a>
    <button v-if="pages.isKept(of)" type="button" class="icon-btn sm danger" title="Delete page" aria-label="Delete page" :disabled="deleting.busy()" @click="remove"><AppIcon name="trash" :size="14" /></button>
  </div>
</template>

<style scoped>
.page-actions {
  flex: none;
  display: flex;
  gap: 2px;
}
</style>
