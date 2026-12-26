<script setup lang="ts">
// The backups that the server makes: where, now or each day, and how the last ones went.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import type { BackupSettings } from '../api/types';
import { bytes, dateTime } from '../lib/format';
import { BACKUP_FAULT } from '../lib/labels';
import { shortPath } from '../lib/workspaceName';
import FolderChooser from '../shell/FolderChooser.vue';
import { useAction } from '../ui/action';
import AppSwitch from '../ui/AppSwitch.vue';
import CopyButton from '../ui/CopyButton.vue';
import { keepFresh } from '../ui/keepFresh';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';

const settings = keepFresh(useResource((signal) => api<BackupSettings>('GET', '/api/backup', undefined, signal)), (now) => !!now?.making);

async function save(change: { folder?: string; daily?: boolean }) {
  settings.data.value = await api<BackupSettings>('PATCH', '/api/backup', change);
}
const switching = useAction((daily: boolean) => save({ daily }), { failed: 'The setting was not saved.' });
const making = useAction(async () => {
  settings.data.value = await api<BackupSettings>('POST', '/api/backup');
}, { failed: 'No backup was made.' });

/** Whether another folder is being chosen. */
const changing = ref(false);
async function choose(folder: string) {
  await save({ folder });
  changing.value = false;
}

const restore = computed(() => {
  const file = settings.data.value?.last?.file ?? '<file>';
  return `wallfacer restore ${/\s/.test(file) ? `"${file}"` : file}`;
});
</script>

<template>
  <LoadState :of="settings" failed="The settings for backups could not be loaded.">
    <template #default="{ value: now }">
      <SettingsCard title="Backups">
        <template #state>
          <button type="button" class="btn quiet" :disabled="!now.folder || now.making || making.busy()" @click="making.run()">{{ now.making ? 'Backing up…' : 'Back up now' }}</button>
        </template>
        <div class="row">
          <span class="row-main">
            <span class="row-title">Folder</span>
            <span v-if="now.folder" class="row-help path-line" :title="now.folder">{{ shortPath(now.folder) }}</span>
            <span class="row-help">Choose one on another disk, or one that a service synchronizes. It is still there when this computer is not.</span>
          </span>
          <span v-if="now.folder" class="row-end">
            <button type="button" class="btn quiet" :aria-expanded="changing" @click="changing = !changing">{{ changing ? 'Cancel' : 'Change…' }}</button>
          </span>
        </div>
        <div v-if="!now.folder || changing" class="row backup-folder">
          <FolderChooser label="Choose a folder…" verb="Use" example="/Volumes/Backup" failed="The folder was not chosen." :use="choose" />
        </div>
        <div class="row">
          <span class="row-main">
            <span class="row-title">Every day</span>
            <span class="row-help">Once a day while Wallfacer runs. The last seven stay. Those that you make yourself are never deleted.</span>
          </span>
          <AppSwitch class="row-end" :on="now.daily" label="Every day" hide-label :disabled="!now.folder" :busy="switching.busy()" @change="switching.run($event)" />
        </div>
        <div v-if="now.fault" class="row">
          <span class="row-main">
            <span class="row-title">The last try failed</span>
            <span class="row-help backup-fault">{{ BACKUP_FAULT[now.fault] }}</span>
          </span>
          <span class="row-end">{{ dateTime(now.failed_at) }}</span>
        </div>
        <div v-if="now.last" class="row">
          <span class="row-main">
            <span class="row-title">Last backup</span>
            <span class="row-help path-line" :title="now.last.file">{{ shortPath(now.last.file) }}</span>
          </span>
          <span class="row-end">{{ dateTime(now.last.at) }} · {{ bytes(now.last.bytes) }}</span>
        </div>
      </SettingsCard>

      <SettingsCard title="What is in a backup">
        <div class="row">
          <span class="row-main">
            <span class="row-title">In it</span>
            <span class="row-help">Tasks with what their agents wrote, notes with their sound, chats, your own events, whiteboards, agents, fleets, system prompts and settings.</span>
          </span>
        </div>
        <div class="row">
          <span class="row-main">
            <span class="row-title">Not in it</span>
            <span class="row-help">Keys and sign-ins, your repositories, and the changes of tasks that have not landed.</span>
          </span>
        </div>
        <div class="row">
          <span class="row-main">
            <span class="row-title">Put one back</span>
            <span class="row-help">Stop Wallfacer, then run this in a terminal. What is there now is moved aside and not deleted.</span>
            <span class="backup-command"><code>{{ restore }}</code><CopyButton :text="restore" label="Copy the command" /></span>
          </span>
        </div>
      </SettingsCard>
    </template>
  </LoadState>
</template>

<style scoped>
.row-end {
  font-size: var(--fs-base);
}
.backup-folder > * {
  flex: 1;
}
.backup-fault {
  color: var(--err-ink);
}
.backup-command {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 4px;
}
.backup-command > code {
  min-width: 0;
  overflow-wrap: anywhere;
}
</style>
