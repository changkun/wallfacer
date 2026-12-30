// How the settings of a workspace are saved: each change by itself, as soon as it is made.
import type { Workspace } from '../../api/types';
import { t } from '../../i18n';
import { useWorkspacesStore } from '../../stores/workspaces';
import { useAction } from '../../ui/action';

export type WorkspaceChange = Parameters<ReturnType<typeof useWorkspacesStore>['update']>[1];

/** Saves changes of the workspace that a page is about, which need not be the one on screen. */
export function useSaving(workspace: () => Workspace) {
  const workspaces = useWorkspacesStore();
  const saving = useAction((change: WorkspaceChange) => workspaces.update(workspace().id, change), {
    failed: t('The change was not saved.'), key: (change) => Object.keys(change)[0],
  });
  return {
    save: (change: WorkspaceChange) => { void saving.run(change); },
    /** Whether a change of this setting is on its way. */
    busy: (setting: string) => saving.busy(setting),
  };
}
