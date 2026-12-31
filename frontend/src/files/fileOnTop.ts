// What Files and Artifacts have in common. The address names the file on top, and a line of it,
// so that any screen can lead to a place in it. What is open follows the address, and the other
// way round. The key that saves, the chat about the file and what happens on disk go with it.
import { watch, type ComputedRef } from 'vue';
import { useRoute, useRouter, type RouteLocationRaw } from 'vue-router';
import { useSubject } from '../chat/subject';
import { parentOf, type Inside } from '../lib/paths';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useShortcuts } from '../ui/shortcuts';
import { useEditorTabsStore } from './editorTabs';
import { useFileTreeStore } from './fileTree';
import { useFolderChanges } from './folderChanges';

interface InAddress {
  /** What the address says, or '' where it names no file. */
  asked: ComputedRef<string>;
  /** The file of this page that it means, or null when there is none of that name. */
  named: ComputedRef<Inside | null>;
  /** Where to go when the file on top was closed and no other is, unless that is the page without a file. */
  left?: () => RouteLocationRaw | undefined;
}

export function useFileOnTop({ asked, named, left }: InAddress) {
  const route = useRoute();
  const router = useRouter();
  const workspace = useOpenWorkspaceStore();
  const tabs = useEditorTabsStore();
  const tree = useFileTreeStore();

  // With nothing to save too, where the browser would offer to save the page.
  useShortcuts({ save: () => { void tabs.save(tabs.activeId); } });
  useFolderChanges(() => [...tabs.tabs, ...tabs.artifacts].map((t) => parentOf(t.path)), tabs.lookAgain);

  tabs.restore();
  watch(() => route.query, () => {
    if (!named.value) {
      tabs.activeId = '';
      return;
    }
    const line = Number(route.query.line) || undefined;
    if (named.value.path === tabs.activeId && !line) return;
    tabs.openFile(named.value.folder, named.value.path, { line });
  }, { immediate: true });

  /** The address names the file on top, also after another workspace was opened. */
  function follow() {
    const path = tabs.activeId;
    if ((named.value?.path ?? asked.value) === path) return;
    const to = !path && named.value ? left?.() : undefined;
    if (to) {
      void router.replace(to);
      return;
    }
    const { file: _file, line: _line, folder: _folder, ...others } = route.query;
    void router[asked.value ? 'replace' : 'push']({ query: path ? { ...others, file: path } : others });
  }
  watch(() => workspace.id, follow);
  // Without one on top the address may name a file that is not here, which the page says.
  watch(() => tabs.activeId, (path) => { if (path || named.value) follow(); });

  useSubject(() => {
    const tab = tabs.find(tabs.activeId);
    if (!tab) return null;
    const text = `@${tree.placeOf(tab.workspace, tab.path)}`;
    return { kind: 'file', id: tab.path, name: tabs.labelFor(tab), give: async () => ({ text }) };
  });
}
