<script setup lang="ts">
// The backups that the server makes: where, now or each day, and how the last ones went.
import { computed, ref } from 'vue';
import { bytes, dateTime } from '../lib/format';
import { BACKUP_FAULT } from '../lib/labels';
import { shortPath } from '../lib/workspaceName';
import FolderChooser from '../shell/FolderChooser.vue';
import { call, type BodyOf } from '../stores/call';
import { useAction } from '../ui/action';
import AppSwitch from '../ui/AppSwitch.vue';
import CommandLine from '../ui/CommandLine.vue';
import { keepFresh } from '../ui/keepFresh';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';

const settings = keepFresh(useResource((signal) => call('GET /api/backup', { signal })), (now) => !!now?.making);

async function save(body: BodyOf<'PATCH /api/backup'>) {
  settings.data.value = await call('PATCH /api/backup', { body });
}
const switching = useAction((daily: boolean) => save({ daily }), { failed: 'The setting was not saved.' });
const making = useAction(async () => {
  settings.data.value = await call('POST /api/backup');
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
            <span class="row-help">Use another disk or a synced folder</span>
          </span>
          <span v-if="now.folder" class="row-end">
            <button type="button" class="btn quiet" :aria-expanded="changing" @click="changing = !changing">{{ changing ? 'Cancel' : 'Change…' }}</button>
          </span>
        </div>
        <div v-if="!now.folder || changing" class="row backup-folder">
          <FolderChooser label="Choose folder…" verb="Use" example="/Volumes/Backup" failed="The folder was not saved." :use="choose" />
        </div>
        <div class="row">
          <span class="row-main">
            <span class="row-title">Daily backup</span>
            <span class="row-help">Keeps the last 7. Manual backups are never deleted.</span>
          </span>
          <AppSwitch class="row-end" :on="now.daily" label="Daily backup" hide-label :disabled="!now.folder" :busy="switching.busy()" @change="switching.run($event)" />
        </div>
        <div v-if="now.fault" class="row">
          <span class="row-main">
            <span class="row-title">Last backup failed</span>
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

      <SettingsCard title="Contents">
        <div class="row">
          <span class="row-main">
            <span class="row-title">Included</span>
            <span class="row-help">Tasks, notes and recordings, chats, events, whiteboards, agents and settings</span>
          </span>
        </div>
        <div class="row">
          <span class="row-main">
            <span class="row-title">Not included</span>
            <span class="row-help">Keys and sign-ins, repositories, and task changes that have not landed</span>
          </span>
        </div>
        <div class="row">
          <span class="row-main">
            <span class="row-title">Restore a backup</span>
            <span class="row-help">Stop Wallfacer and run this command. Your current data is moved aside, not deleted.</span>
            <CommandLine :command="restore" />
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
</style>
