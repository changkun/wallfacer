// Has the open workspace show the tasks of the person alone again.
import { t } from '../i18n';
import { call } from '../stores/call';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';

export function useLeavingBoard() {
  const workspaces = useWorkspacesStore();
  const dialog = useDialogStore();
  const leaving = useAction(async () => { await workspaces.put(await call('POST /team/leave')); }, { failed: t('Leaving the board failed.') });

  /** While the person sees the board, others lose something by it. */
  async function leave(seen: boolean) {
    const sure = !seen || await dialog.confirm({
      title: t('Leave board?'),
      message: t('Your open tasks stay in this workspace with their changes. On the board they become unassigned, without your changes.'),
      confirmLabel: t('Leave'),
    });
    if (sure) await leaving.run();
  }
  return { leave, busy: () => leaving.busy() };
}
