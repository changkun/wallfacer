// The settings that a workspace has of its own, as pages of the settings: whose they are, and
// which of them there are for it.
import { computed, type Component } from 'vue';
import { useRoute } from 'vue-router';
import { t } from '../../i18n';
import type { WorkspacePage } from '../../lib/links';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useOrganizationsStore } from '../../stores/organizations';
import { useWorkspacesStore } from '../../stores/workspaces';
import GeneralTab from './GeneralTab.vue';
import HooksTab from './HooksTab.vue';
import InboxTab from './InboxTab.vue';
import LinearTeamsTab from './LinearTeamsTab.vue';
import ShippingTab from './ShippingTab.vue';
import TeamTab from './TeamTab.vue';

export const WORKSPACE_PANELS: Record<WorkspacePage, Component> = {
  workspace: GeneralTab, hooks: HooksTab, shipping: ShippingTab, team: TeamTab, 'linear-teams': LinearTeamsTab, inbox: InboxTab,
};
export const isOfWorkspace = (tab: string): tab is WorkspacePage => Object.hasOwn(WORKSPACE_PANELS, tab);

export function useWorkspacePages() {
  const route = useRoute();
  const workspaces = useWorkspacesStore();
  const open = useOpenWorkspaceStore();
  const organizations = useOrganizationsStore();

  /** The workspace that the address names, or '' where it means the one on screen. */
  const named = computed(() => (typeof route.query.of === 'string' ? route.query.of : ''));
  const workspace = computed(() => {
    const id = named.value || open.id;
    // One that was made a moment ago may not be in the list yet.
    return workspaces.workspaces.find((w) => w.id === id) ?? (id === open.id ? open.state?.workspace : undefined);
  });
  const name = computed(() => workspaces.nameOf(workspace.value?.id ?? '') || workspaces.activeName);
  /** Its name alone, which gives its mark a color. */
  const mark = computed(() => workspaces.partsOf(workspace.value?.id ?? '').label || name.value);

  const hasTeam = computed(() => {
    const { data, error, loading } = organizations.here;
    if (workspace.value?.team_board || organizations.owners.length || error.value) return true;
    // While it is not known yet, the page is there if it is likely to stay.
    return loading.value && !data.value && (!!workspace.value?.organization || route.query.tab === 'team');
  });
  /** Those with something on them. A workspace without a folder has a name and can be given one. */
  const pages = computed<{ id: WorkspacePage; label: string }[]>(() => {
    const folders = !!workspace.value?.folders.length;
    const all: { id: WorkspacePage; label: string; there: boolean }[] = [
      { id: 'workspace', label: t('General'), there: !!workspace.value },
      { id: 'hooks', label: t('Hooks'), there: folders },
      { id: 'shipping', label: t('Shipping'), there: folders },
      { id: 'inbox', label: t('Inbox sources'), there: folders },
      { id: 'team', label: t('Team'), there: !!workspace.value && hasTeam.value },
      { id: 'linear-teams', label: t('Linear teams'), there: folders && !!open.state?.linear },
    ];
    return all.filter((p) => p.there);
  });

  return { named, workspace, name, mark, pages };
}
