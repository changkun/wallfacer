import { useRouter } from 'vue-router';
import { ApiError } from '../api/client';
import { OPEN_CHAT } from '../lib/links';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';

/**
 * Opens the workspace of a folder. A new one opens on the chat, because its board has nothing on
 * it. When several organizations could have it, WhoseWorkspace.vue asks first.
 */
export function useOpenFolder(): (path: string, organization?: string) => Promise<void> {
  const router = useRouter();
  const ui = useUiStore();
  const workspaces = useWorkspacesStore();
  return async (path, organization) => {
    const known = new Set(workspaces.workspaces.map((w) => w.id));
    try {
      await workspaces.openFolder(path, organization);
    } catch (e) {
      if (!(e instanceof ApiError && e.code === 'workspace_organization_needed')) throw e;
      ui.folderToGive = path;
      return;
    }
    if (!known.has(workspaces.activeId)) await router.push(OPEN_CHAT);
  };
}
