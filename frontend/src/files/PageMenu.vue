<script setup lang="ts">
// What can be done with a page as a whole.
import { computed } from 'vue';
import type { PageFile } from '../api/types';
import { basename } from '../lib/paths';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import type { MenuItem } from '../ui/AppMenu.vue';
import BarMenu from '../ui/BarMenu.vue';
import { useDialogStore } from '../ui/dialog';
import { useEditorTabsStore } from './editorTabs';
import { usePagesStore } from './pages';

const props = defineProps<{ of: PageFile; /** Commands of the screen, above those of the page. */ first?: MenuItem[]; /** And below them. */ last?: readonly MenuItem[] }>();
const emit = defineEmits<{ select: [string] }>();
const pages = usePagesStore();
const tabs = useEditorTabsStore();
const dialog = useDialogStore();

const items = computed<MenuItem[]>(() => [
  ...(props.first ?? []),
  { id: 'open', label: 'Open', icon: 'external', separated: !!props.first?.length },
  { id: 'download', label: 'Download', icon: 'download' },
  ...(pages.isKept(props.of) ? [{ id: 'delete', label: 'Delete', icon: 'trash', danger: true, separated: true, disabled: deleting.busy() } as const] : []),
  ...(props.last ?? []),
]);

const deleting = useAction(async (page: PageFile) => {
  await call('DELETE /pages', { query: { path: page.path } });
  tabs.drop(pages.pathOf(page));
  await pages.list.reload();
}, { failed: 'The page was not deleted.' });
async function remove() {
  const page = props.of;
  const sure = await dialog.confirm({
    title: 'Delete page?', message: `“${pages.nameOf(page)}” will be permanently deleted.`, confirmLabel: 'Delete', danger: true,
  });
  if (sure) void deleting.run(page);
}
function follow(page: PageFile, how: Partial<HTMLAnchorElement>) {
  Object.assign(document.createElement('a'), { href: page.url, ...how }).click();
}
function pick(id: string) {
  if (props.last?.some((item) => item.id === id)) emit('select', id);
  else if (id === 'open') follow(props.of, { target: '_blank', rel: 'noopener' });
  else if (id === 'download') follow(props.of, { download: basename(props.of.path) });
  else if (id === 'delete') void remove();
  else emit('select', id);
}
</script>

<template>
  <BarMenu :items="items" :label="`More for “${basename(of.path)}”`" @select="pick" />
</template>
