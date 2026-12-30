<script setup lang="ts">
// The computers that act for a person on this server.
import type { Computer } from '../api/types';
import { t } from '../i18n';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import SettingsCard from '../ui/SettingsCard.vue';
import LoadState from '../ui/LoadState.vue';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { useResource } from '../ui/resource';
import { useProfileStore } from './profile';

const profile = useProfileStore();
const dialog = useDialogStore();
const now = useNow();
const computers = useResource((signal) => profile.ask('GET /api/me/computers', { signal }));
const address = window.location.origin;

const removing = useAction(async (c: Computer) => {
  await profile.ask('DELETE /api/me/computers/{id}', { id: c.id });
  await computers.reload();
}, { failed: t('The computer was not disconnected.'), key: (c) => c.id });

async function remove(c: Computer) {
  const sure = await dialog.confirm({
    title: t('Disconnect {0}?', c.name), message: t('Wallfacer keeps running there, without this organization.'), confirmLabel: t('Disconnect'), danger: true,
  });
  if (sure) await removing.run(c);
}
</script>

<template>
  <SettingsCard title="Computers">
    <LoadState :of="computers" failed="The computers could not be loaded." :is-empty="(list) => !list.length">
      <template #default="{ value }">
        <div v-for="c in value" :key="c.id" class="row">
          <div class="row-main in-line">
            <span class="row-title">{{ c.name }}</span>
            <span class="row-help">{{ c.organization }} · <span :title="dateTime(c.seen, now)">connected {{ ago(c.seen, now) }}</span></span>
          </div>
          <button type="button" class="btn quiet danger" :disabled="removing.busy(c.id)" @click="remove(c)">Disconnect</button>
        </div>
      </template>
      <template #empty>
        <p class="row row-help none"><span>To connect a computer, open Settings › Organizations in Wallfacer on it, and enter <code>{{ address }}</code>.</span></p>
      </template>
    </LoadState>
  </SettingsCard>
</template>

<style scoped>
.none {
  margin: 0;
  overflow-wrap: anywhere;
}
</style>
