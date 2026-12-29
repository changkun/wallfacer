<script setup lang="ts">
// The settings, one subject on a page: those of the person, those of a workspace, and those of
// this installation.
// The address names the open page (?tab=), so a link can lead to it and a reload stays on it. It
// names the workspace too (?of=) when that is not the one on screen.
import { computed, nextTick, watch, type Component } from 'vue';
import { useRoute } from 'vue-router';
import AnalyticsTab from '../analytics/AnalyticsTab.vue';
import WorkspacesProblem from '../shell/WorkspacesProblem.vue';
import { useWorkspacesStore } from '../stores/workspaces';
import EmptyPage from '../ui/EmptyPage.vue';
import PageFrame from '../ui/PageFrame.vue';
import PageList from '../ui/PageList.vue';
import AppearanceTab from './AppearanceTab.vue';
import ComputerTab from './ComputerTab.vue';
import ConnectionsTab from './ConnectionsTab.vue';
import DevicesTab from './DevicesTab.vue';
import ExecutionTab from './ExecutionTab.vue';
import ModelsTab from './ModelsTab.vue';
import NotificationsTab from './NotificationsTab.vue';
import OrganizationsTab from './OrganizationsTab.vue';
import PromptsTab from './PromptsTab.vue';
import RecordingTab from './RecordingTab.vue';
import { isOfWorkspace, useWorkspacePages, WORKSPACE_PANELS } from './workspace/pages';

const PANELS: Record<string, Component> = {
  execution: ExecutionTab, models: ModelsTab, prompts: PromptsTab, appearance: AppearanceTab, notifications: NotificationsTab, analytics: AnalyticsTab,
  connections: ConnectionsTab, organizations: OrganizationsTab,
  devices: DevicesTab, recording: RecordingTab, computer: ComputerTab,
  ...WORKSPACE_PANELS,
};
/** Names that links from elsewhere may still use. */
const EARLIER: Record<string, string> = { harness: 'models', sandbox: 'models' };
/** What a page has of these names. A link to one leads to it there. */
const PARTS: Record<string, string> = {
  github: 'connections', linear: 'connections', calendars: 'connections',
  storage: 'computer', backup: 'computer', about: 'computer',
};

const route = useRoute();
const workspaces = useWorkspacesStore();
const { named, workspace, name, mark, pages } = useWorkspacePages();

// The list stays that of the workspace, whichever page is opened next.
const entry = ({ id, label }: { id: string; label: string }) => ({ id, label, to: { path: '/settings', query: { tab: id, ...(named.value && { of: named.value }) } } });
const group = (title: string, ...entries: [string, string][]) => ({ name: title, entries: entries.map(([id, label]) => entry({ id, label })) });
const groups = computed(() => [
  group('Preferences', ['execution', 'Execution'], ['models', 'Models'], ['prompts', 'System prompts'], ['appearance', 'General'], ['notifications', 'Notifications'], ['recording', 'Recording']),
  ...(workspace.value ? [{
    name: name.value, mark: mark.value,
    // The costs are known of the workspace on screen.
    entries: [...pages.value, ...(workspaces.isActive(workspace.value.id) ? [{ id: 'analytics', label: 'Analytics' }] : [])].map(entry),
  }] : []),
  group('System', ['connections', 'Connections'], ['organizations', 'Organizations'], ['devices', 'Devices'], ['computer', 'This computer']),
]);

const tab = computed(() => String(route.query.tab));
const asked = computed(() => EARLIER[tab.value] ?? PARTS[tab.value] ?? tab.value);
/** The page to show, and none when the workspace whose page is asked for is not there. */
const open = computed(() => {
  const entries = groups.value.flatMap((g) => g.entries);
  const find = (id: string) => entries.find((e) => e.id === id);
  return find(asked.value) ?? (isOfWorkspace(asked.value) || asked.value === 'analytics' ? find('workspace') : entries[0]);
});
const about = computed(() => (open.value && isOfWorkspace(open.value.id) ? { workspace: workspace.value } : PARTS[tab.value] ? { part: tab.value } : {}));

// A link can name a control of the page, on which it is then.
watch([() => route.hash, () => open.value?.id], async ([hash]) => {
  if (!hash) return;
  await nextTick();
  document.getElementById(hash.slice(1))?.focus();
}, { immediate: true });
</script>

<template>
  <PageList v-slot="{ narrow, listed }" label="Settings" :home="{ path: '/settings', query: named ? { of: named } : {} }" :groups="groups" :open="open?.id ?? asked" :chosen="!!route.query.tab">
    <!-- The list has the name of the workspace, and so has its first page. -->
    <PageFrame width="column" :title="listed ? '' : open?.label" :description="narrow && 'workspace' in about && open?.id !== 'workspace' ? name : undefined">
      <!-- Kept alive: what is typed on one page is still there after a look at another.
           Analytics has nothing typed, and counts again at each look. -->
      <div v-if="open" class="settings-tab"><KeepAlive exclude="AnalyticsTab"><component :is="PANELS[open.id]" v-if="!listed" :key="'workspace' in about ? `${open.id} ${about.workspace!.id}` : open.id" v-bind="about" /></KeepAlive></div>
      <WorkspacesProblem v-else-if="workspaces.error" />
      <EmptyPage v-else :line="named ? 'Workspace not found' : 'No workspace open'" />
    </PageFrame>
  </PageList>
</template>

<style scoped>
.settings-tab {
  display: flex;
  flex-direction: column;
  gap: 32px;
}
</style>
