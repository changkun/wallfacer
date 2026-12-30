<script setup lang="ts">
// The other devices of the person that use this console, such as their phone.
import type { OtherDevice } from '../api/types';
import { t } from '../i18n';
import { ago, date } from '../lib/format';
import { useNow } from '../lib/useNow';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';
import { useWhileSeen } from '../ui/whileSeen';
import ConnectDevice from './ConnectDevice.vue';

const devices = useResource((signal) => call('GET /api/devices', { signal }));
// A device that enters a code tells only the server.
useWhileSeen(() => devices.reload(), 3000);
const now = useNow();
const dialog = useDialogStore();

const removing = useAction(async (one: OtherDevice) => {
  await call('DELETE /api/devices/{id}', { id: one.id });
  await devices.reload();
}, { failed: t('The device was not removed.'), key: (one) => one.id });
async function remove(one: OtherDevice) {
  const sure = await dialog.confirm({
    title: t('Remove {0}?', one.name), message: t('It loses access immediately. Use a new code to connect it again.'), confirmLabel: t('Remove'), danger: true,
  });
  if (sure) await removing.run(one);
}
</script>

<template>
  <LoadState v-slot="{ value: found }" :of="devices" failed="The devices could not be loaded.">
    <ConnectDevice :found="found" @chosen="devices.data.value = $event" />
    <SettingsCard v-if="found.devices.length" title="Connected">
      <div v-for="one in found.devices" :key="one.id" class="row">
        <span class="row-main">
          <span class="row-title">{{ one.name }}</span>
          <span class="row-help">Added {{ date(one.added, now) }} · last used {{ ago(one.seen, now) }}</span>
        </span>
        <span class="row-end"><button type="button" class="btn quiet danger" :aria-label="t('Remove {0}', one.name)" :disabled="removing.busy(one.id)" @click="remove(one)">Remove</button></span>
      </div>
    </SettingsCard>
  </LoadState>
</template>
