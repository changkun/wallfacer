import { useRouter } from 'vue-router';
import { ApiError } from '../api/client';
import { useChatStore } from '../chat/chats';
import { useChatPrefs } from '../chat/prefs';
import { NEW } from '../chat/talks';
import { projectLink } from '../lib/links';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import { t } from '../i18n';

export interface Opening {
  /** To whom a new workspace belongs. */
  organization?: string;
  /** An agent looks through a new one at once, and proposes what is worth doing. */
  look?: boolean;
}

/**
 * Opens the workspace of a folder. A new one opens on the page of its first project, because its
 * board has nothing on it. When several organizations could have it, WhoseWorkspace.vue asks first.
 */
export function useOpenFolder(): (path: string, how?: Opening) => Promise<void> {
  const router = useRouter();
  const ui = useUiStore();
  const workspaces = useWorkspacesStore();
  // It is in the field of the chat again when it is not sent.
  const asking = useAction(() => useChatStore().send(NEW, { text: '/next', model: useChatPrefs().model, spec: '' }), { failed: t('The message was not sent.') });
  return async (path, { organization, look = false } = {}) => {
    const known = new Set(workspaces.workspaces.map((w) => w.id));
    try {
      await workspaces.openFolder(path, organization);
    } catch (e) {
      if (!(e instanceof ApiError && e.code === 'workspace_organization_needed')) throw e;
      ui.folderToGive = { path, look };
      return;
    }
    if (known.has(workspaces.activeId)) return;
    await router.push(projectLink(''));
    if (look) void asking.run();
  };
}
