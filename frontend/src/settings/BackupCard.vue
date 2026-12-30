<script setup lang="ts">
// The backups that the server makes: where, now or each day, and how the last ones went.
import { ref } from 'vue';
import { t } from '../i18n';
import { bytes, dateTime } from '../lib/format';
import { BACKUP_FAULT } from '../lib/labels';
import { shortPath } from '../lib/workspaceName';
import FolderChooser from '../shell/FolderChooser.vue';
import { call, type BodyOf } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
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
const switching = useAction((daily: boolean) => save({ daily }), { failed: t('The setting was not saved.') });
const making = useAction(async () => {
  settings.data.value = await call('POST /api/backup');
}, { failed: t('No backup was made.') });

/** Whether another folder is being chosen. */
const changing = ref(false);
async function choose(folder: string) {
  await save({ folder });
  changing.value = false;
}
/** Whether the command that puts the last backup back is shown. */
const restoring = ref(false);
</script>

<template>
  <SettingsCard title="Backup">
    <template #state>
      <button
        v-if="settings.data.value" type="button" class="btn quiet" :disabled="!settings.data.value.folder || settings.data.value.making || making.busy()"
        @click="making.run()"
      >{{ settings.data.value.making ? t('Backing up…') : t('Back up') }}</button>
    </template>
    <LoadState v-slot="{ value: now }" :of="settings" :lines="2" failed="The settings for backups could not be loaded.">
      <div class="row row-stacks">
        <span class="row-title backup-name">Folder</span>
        <span v-if="now.folder && !changing" class="row-end backup-value">
          <span class="path-line" :title="now.folder">{{ shortPath(now.folder) }}</span>
          <button type="button" class="btn quiet" @click="changing = true">Change…</button>
        </span>
        <span v-else class="row-end backup-value backup-folder">
          <FolderChooser in-row label="Browse…" verb="Use" example="/Volumes/Backup" failed="The folder was not saved." :use="choose" />
          <button v-if="now.folder" type="button" class="btn quiet" @click="changing = false">Cancel</button>
        </span>
      </div>
      <div class="row">
        <span class="row-main"><span class="row-title">Daily</span></span>
        <AppSwitch class="row-end" :on="now.daily" label="Daily backup" hide-label :disabled="!now.folder" :busy="switching.busy()" @change="switching.run($event)" />
      </div>
      <div v-if="now.fault" class="row">
        <span class="row-main">
          <span class="row-title">Failed</span>
          <span class="row-help backup-fault">{{ BACKUP_FAULT[now.fault] }}</span>
        </span>
        <span class="row-end">{{ dateTime(now.failed_at) }}</span>
      </div>
      <template v-if="now.last">
        <div class="row">
          <span class="row-main">
            <span class="row-title">Latest</span>
            <span class="row-help">{{ dateTime(now.last.at) }} · {{ bytes(now.last.bytes) }}</span>
          </span>
          <button type="button" class="btn quiet" :aria-expanded="restoring" @click="restoring = !restoring">Restore <AppIcon :name="restoring ? 'chevron-down' : 'chevron-right'" :size="12" /></button>
        </div>
        <div v-if="restoring" class="row">
          <span class="row-main">
            <span class="row-help">Stop Wallfacer, run this command, then start it again.</span>
            <CommandLine :command="now.restore" />
          </span>
        </div>
      </template>
    </LoadState>
  </SettingsCard>
</template>

<style scoped>
/* The value takes what the name leaves of the row. */
.backup-name {
  flex: none;
}
.backup-value {
  flex: 0 1 auto;
  min-width: 0;
}
.backup-folder {
  width: 420px;
  max-width: 100%;
}
.backup-fault {
  color: var(--err-ink);
}
</style>
