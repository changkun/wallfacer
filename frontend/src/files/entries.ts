// Making, renaming and deleting files and folders. Only the disk changes; git sees it as it
// sees the same from any other program. The list and the open files follow.
import { t } from '../i18n';
import { parentOf, pathIn } from '../lib/paths';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import type { MenuItem } from '../ui/AppMenu.vue';
import { useDialogStore } from '../ui/dialog';
import { useEditorTabsStore } from './editorTabs';
import { useFileTreeStore, type Entry } from './fileTree';

export type Made = 'file' | 'dir';

/** What can be done with a file or a folder that is not one of the workspace itself. */
export const CHANGE: readonly MenuItem<'rename' | 'delete'>[] = [
  { id: 'rename', label: t('Rename'), icon: 'edit', separated: true }, { id: 'delete', label: t('Delete'), icon: 'trash', danger: true },
];

export function useEntries() {
  const tree = useFileTreeStore();
  const tabs = useEditorTabsStore();
  const dialog = useDialogStore();

  /** Makes something empty in a folder and returns its path. */
  async function make(type: Made, root: string, folder: string, name: string): Promise<string> {
    await call('POST /explorer/entry', { body: { workspace: root, folder, name, type } });
    await tree.load(root, folder);
    return pathIn(folder, name);
  }

  /** Gives an entry another name and returns its new path. */
  async function rename(row: Entry, name: string): Promise<string> {
    await call('PATCH /explorer/entry', { body: { workspace: row.root, path: row.path, name } });
    const folder = parentOf(row.path);
    const to = pathIn(folder, name);
    tree.move(row.path, to);
    tabs.move(row.path, to);
    await tree.load(row.root, folder);
    return to;
  }

  const deleting = useAction(async (row: Entry, contents: boolean) => {
    await call('DELETE /explorer/entry', { query: { workspace: row.root, path: row.path, ...(contents && { contents: 'true' }) } });
    tabs.forget(row.path);
    await tree.load(row.root, parentOf(row.path));
  }, { failed: t('The deletion failed.'), key: (row) => row.id });

  /** Deletes what an entry stands for once the person knows what is lost, and tells whether it is gone. */
  async function remove(row: Entry): Promise<boolean> {
    const full = row.isFolder && await hasContent(row);
    const edited = tabs.isEditedIn(row.path);
    const lost = full
      ? edited ? t('“{0}” and everything in it will be permanently deleted, with your unsaved changes.', row.name) : t('“{0}” and everything in it will be permanently deleted.', row.name)
      : edited ? t('“{0}” will be permanently deleted, with your unsaved changes.', row.name) : t('“{0}” will be permanently deleted.', row.name);
    const sure = await dialog.confirm({
      title: row.isFolder ? t('Delete folder?') : t('Delete file?'), message: lost, confirmLabel: t('Delete'), danger: true,
    });
    return sure && deleting.run(row, full);
  }
  // Of a folder that cannot be read nobody knows that it is empty, and the server refuses then.
  const hasContent = (row: Entry) => call('GET /explorer/tree', { query: { workspace: row.root, path: row.path } }).then((list) => list.length > 0, () => false);

  return { make, rename, remove, deleting };
}
