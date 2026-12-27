// Opens a board of the team in a workspace of this computer, which is made the first time.
import { api } from '../api/client';
import type { Workspace } from '../api/types';
import { useWorkspacesStore } from '../stores/workspaces';

export function useOpenBoard() {
  const workspaces = useWorkspacesStore();
  /** folders are those of the repositories that no workspace here has. */
  return async (board: string, folders: string[] = []) => {
    const ws = await workspaces.put(await api<Workspace>('POST', `/api/team/boards/${board}/open`, { folders }));
    await workspaces.activate(ws.id);
  };
}
