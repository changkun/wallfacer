<script setup lang="ts">
import PageFrame from '../ui/PageFrame.vue';
import PageTabs from '../ui/PageTabs.vue';
import AboutTab from './AboutTab.vue';
import AppearanceTab from './AppearanceTab.vue';
import BackupTab from './BackupTab.vue';
import CalendarsTab from './CalendarsTab.vue';
import ExecutionTab from './ExecutionTab.vue';
import GithubTab from './GithubTab.vue';
import LinearTab from './LinearTab.vue';
import ModelsTab from './ModelsTab.vue';
import NotificationsTab from './NotificationsTab.vue';
import OrganizationsTab from './OrganizationsTab.vue';
import RecordingTab from './RecordingTab.vue';

const TABS = [
  { id: 'execution', label: 'Execution' },
  { id: 'models', label: 'Models', also: ['harness', 'sandbox'] },
  { id: 'appearance', label: 'Appearance' },
  { id: 'notifications', label: 'Notifications' },
  { id: 'organizations', label: 'Organizations' },
  { id: 'github', label: 'GitHub' },
  { id: 'linear', label: 'Linear' },
  { id: 'calendars', label: 'Calendars' },
  { id: 'recording', label: 'Recording' },
  { id: 'backup', label: 'Backup' },
  { id: 'about', label: 'About' },
] as const;
const PANELS = {
  execution: ExecutionTab, models: ModelsTab, appearance: AppearanceTab, notifications: NotificationsTab,
  organizations: OrganizationsTab, github: GithubTab, linear: LinearTab, calendars: CalendarsTab, recording: RecordingTab, backup: BackupTab, about: AboutTab,
};
</script>

<template>
  <PageFrame title="Settings">
    <PageTabs v-slot="{ tab }" label="Settings" :tabs="TABS">
      <!-- Kept alive: what is typed in one tab is still there after a look at another. -->
      <div class="settings-tab"><KeepAlive><component :is="PANELS[tab]" /></KeepAlive></div>
    </PageTabs>
  </PageFrame>
</template>

<style scoped>
.settings-tab {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
