<script setup lang="ts">
// What holds for this computer, one subject on a page, and what the open workspace spent.
// The address names the open page (?tab=), so a link can lead to it and a reload stays on it.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import AnalyticsTab from '../analytics/AnalyticsTab.vue';
import { useWorkspacesStore } from '../stores/workspaces';
import PageFrame from '../ui/PageFrame.vue';
import PageList from '../ui/PageList.vue';
import AboutTab from './AboutTab.vue';
import AppearanceTab from './AppearanceTab.vue';
import BackupTab from './BackupTab.vue';
import CalendarsTab from './CalendarsTab.vue';
import DevicesTab from './DevicesTab.vue';
import ExecutionTab from './ExecutionTab.vue';
import GithubTab from './GithubTab.vue';
import LinearTab from './LinearTab.vue';
import ModelsTab from './ModelsTab.vue';
import NotificationsTab from './NotificationsTab.vue';
import OrganizationsTab from './OrganizationsTab.vue';
import RecordingTab from './RecordingTab.vue';
import StorageTab from './StorageTab.vue';

const PANELS = {
  execution: ExecutionTab, models: ModelsTab, appearance: AppearanceTab, notifications: NotificationsTab, analytics: AnalyticsTab,
  github: GithubTab, linear: LinearTab, calendars: CalendarsTab, organizations: OrganizationsTab,
  devices: DevicesTab, recording: RecordingTab, storage: StorageTab, backup: BackupTab, about: AboutTab,
};
type Id = keyof typeof PANELS;
const entry = (id: Id, label: string) => ({ id, label, to: { path: '/settings', query: { tab: id } } });
const GROUPS = [
  {
    name: 'General',
    entries: [
      entry('execution', 'Execution'), entry('models', 'Models'), entry('appearance', 'Appearance'), entry('notifications', 'Notifications'),
      entry('analytics', 'Analytics'),
    ],
  },
  { name: 'Connections', entries: [entry('github', 'GitHub'), entry('linear', 'Linear'), entry('calendars', 'Calendars'), entry('organizations', 'Organizations')] },
  { name: 'This computer', entries: [entry('devices', 'Other devices'), entry('recording', 'Recording'), entry('storage', 'Storage'), entry('backup', 'Backup'), entry('about', 'About')] },
];
const ENTRIES = GROUPS.flatMap((g) => g.entries);
/** Names that links from elsewhere may still use. */
const EARLIER: Record<string, Id> = { harness: 'models', sandbox: 'models' };

const route = useRoute();
const open = computed(() => {
  const asked = String(route.query.tab);
  return ENTRIES.find((e) => e.id === (EARLIER[asked] ?? asked)) ?? ENTRIES[0];
});
// The other pages are the same in every workspace.
const workspaces = useWorkspacesStore();
const whose = computed(() => (open.value.id === 'analytics' && workspaces.activeName ? `Workspace ${workspaces.activeName}` : undefined));
</script>

<template>
  <PageList label="Settings" choice="Page of the settings" :groups="GROUPS" :open="open.id">
    <PageFrame :title="open.label" :description="whose">
      <!-- Kept alive: what is typed on one page is still there after a look at another.
           Analytics and Storage have nothing typed, and count again at each look. -->
      <div class="settings-tab"><KeepAlive exclude="AnalyticsTab,StorageTab"><component :is="PANELS[open.id]" /></KeepAlive></div>
    </PageFrame>
  </PageList>
</template>

<style scoped>
.settings-tab {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
