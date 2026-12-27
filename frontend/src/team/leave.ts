// Has the open workspace show the tasks of the person alone again.
import { api } from '../api/client';
import type { Workspace } from '../api/types';
import { inWorkspace } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';

export function useLeavingBoard() {
  const workspaces = useWorkspacesStore();
  const dialog = useDialogStore();
  const leaving = useAction(async () => { await workspaces.put(await api<Workspace>('POST', inWorkspace('/team/leave'))); }, { failed: 'The workspace still shows the board of the team.' });

  /** While the person sees the board, others lose something by it. */
  async function leave(seen: boolean) {
    const sure = !seen || await dialog.confirm({
      title: 'Show only your own tasks here?',
      message: 'Your open tasks stay in this workspace with all that was done. On the board of the team they are there for whoever wants them, without your changes.',
      confirmLabel: 'Show only mine',
    });
    if (sure) await leaving.run();
  }
  return { leave, busy: () => leaving.busy() };
}
