// A folder is chosen in the folder window of the system, or by its path, which
// works everywhere. The menu of workspaces, the first page and the settings of
// a workspace share this; use says what happens with the folder.
import { ref, watch } from 'vue';
import { useAction } from '../ui/action';
import { useWorkspacesStore } from '../stores/workspaces';

export function useFolderChoice(use: (path: string) => Promise<unknown>, failed: string) {
  const workspaces = useWorkspacesStore();
  /** What is in the field for the path, and the field itself. */
  const typed = ref('');
  const field = ref<HTMLInputElement | null>(null);

  // A path can still be typed while the window is open.
  const action = useAction(async (way: 'window' | 'path') => {
    const path = way === 'path' ? typed.value.trim() : await workspaces.pickFolder();
    if (path) await use(path);
  }, { failed, inline: true, key: (way) => way });
  watch(typed, action.clearError);

  /** Opens the window, or goes to the field where there is none. */
  async function choose() {
    if (workspaces.folderWindow) await action.run('window');
    if (!workspaces.folderWindow) field.value?.focus();
  }
  const enter = () => action.run('path');

  return { typed, field, choose, enter, busy: action.busy, error: action.error };
}
