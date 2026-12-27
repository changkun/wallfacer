// The boards of the team that no workspace of this computer shows, and the way to open one.
// The first time, a workspace is made for it.
import { computed } from 'vue';
import { api } from '../api/client';
import type { TeamBoardHere, Workspace } from '../api/types';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';

/** They are a help where they are shown, so nothing is said when they cannot be loaded. */
export function useUnopenedBoards() {
  const ui = useUiStore();
  const all = useResource(async (signal) => (await api<{ boards: TeamBoardHere[] }>('GET', '/api/team/boards', undefined, signal)).boards);
  const boards = computed(() => (all.data.value ?? []).filter((b) => !b.workspace));
  const openBoard = useOpenBoard();
  const opening = useAction((id: string) => openBoard(id), { failed: 'The board was not opened.' });
  /** Asks first for the folders that no workspace here has. */
  function open(board: TeamBoardHere) {
    if (board.missing.length) ui.openBoard = board;
    else void opening.run(board.id);
  }
  return { boards, open, busy: () => opening.busy() };
}

export function useOpenBoard() {
  const workspaces = useWorkspacesStore();
  /** folders are those of the repositories that no workspace here has. */
  return async (board: string, folders: string[] = []) => {
    const ws = await workspaces.put(await api<Workspace>('POST', `/api/team/boards/${board}/open`, { folders }));
    await workspaces.activate(ws.id);
  };
}
