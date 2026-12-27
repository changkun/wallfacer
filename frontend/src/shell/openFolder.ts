import { useRouter } from 'vue-router';
import { CHAT } from '../lib/links';
import { useWorkspacesStore } from '../stores/workspaces';

/** Opens the workspace of a folder. A new one opens on the chat, because its board has nothing on it. */
export function useOpenFolder(): (path: string) => Promise<void> {
  const router = useRouter();
  const workspaces = useWorkspacesStore();
  return async (path) => {
    const known = new Set(workspaces.workspaces.map((w) => w.id));
    await workspaces.openFolder(path);
    if (!known.has(workspaces.activeId)) await router.push(CHAT);
  };
}
