<script setup lang="ts">
// What the working copies of the tasks take on the disk, and freeing it.
import { onActivated } from 'vue';
import { t, tn } from '../i18n';
import { bytes, count } from '../lib/format';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';

const storage = useResource((signal) => call('GET /api/storage', { signal }));
// The page stays alive while another is looked at, and the number grows old.
onActivated(() => { if (!storage.loading.value) void storage.reload(); });

const dialog = useDialogStore();
const freeing = useAction(async () => {
  const became = await call('DELETE /api/storage');
  await storage.reload();
  return became;
}, {
  failed: t('Freeing space failed.'),
  done: ({ freed, kept }) => (kept
    ? tn(freed, 'Files of {0} task deleted, {1} skipped', 'Files of {0} tasks deleted, {1} skipped', count(kept))
    : tn(freed, 'Files of {0} task deleted', 'Files of {0} tasks deleted')),
});
async function free() {
  const sure = await dialog.confirm({
    title: t('Free space?'),
    message: t('Deletes the files of working copies that are not in use. Changes are kept and restored when a task continues. Files that Git ignores, such as installed packages and .env, are not.'),
    confirmLabel: t('Delete files'), danger: true,
  });
  if (sure) await freeing.run();
}
</script>

<template>
  <SettingsCard title="Storage">
    <LoadState v-slot="{ value }" :of="storage" :lines="1" failed="Storage usage could not be loaded.">
      <div class="row">
        <span class="row-main">
          <span class="row-title">Working copies</span>
          <span class="row-help">Files are deleted after 7 days without use. Changes are kept.</span>
        </span>
        <span class="row-end">
          <span class="storage-size">{{ bytes(value.bytes) }}</span>
          <button type="button" class="btn quiet" :disabled="!value.tasks || freeing.busy()" @click="free">Free space</button>
        </span>
      </div>
    </LoadState>
  </SettingsCard>
</template>

<style scoped>
.storage-size {
  font-size: var(--fs-base);
  color: var(--ink-2);
  font-variant-numeric: tabular-nums;
}
</style>
