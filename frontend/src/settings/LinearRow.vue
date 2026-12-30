<script setup lang="ts">
// The connection to Linear: the key of the person, then whose it is.
import { computed, ref } from 'vue';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import LogoMark from '../ui/LogoMark.vue';
import OpenRow from '../ui/OpenRow.vue';
import { useResource } from '../ui/resource';

/** Where a person makes a key, and deletes it. */
const KEYS = 'https://linear.app/settings/account/security';

const open = defineModel<boolean>('open', { default: false });
const workspace = useOpenWorkspaceStore();
const connection = useResource((signal) => call('GET /api/linear', { signal }));
const state = computed(() => {
  const now = connection.data.value;
  if (!now) return connection.error.value ? { look: 'state-warn', label: t('Not loaded') } : undefined;
  if (now.ended) return { look: 'state-warn', label: t('Expired') };
  return now.connected ? { look: 'state-ok', label: t('Connected') } : undefined;
});

const key = ref('');
const disconnected = ref(false);
const connecting = useAction(async () => {
  connection.data.value = await call('PUT /api/linear', { body: { key: key.value.trim() } });
  key.value = '';
  disconnected.value = false;
  await workspace.load(); // which says whether a task can begin with an issue
}, { failed: t('Linear was not connected.'), inline: true });
const disconnecting = useAction(async () => {
  await call('DELETE /api/linear');
  await Promise.all([connection.reload(), workspace.load()]);
  disconnected.value = true;
}, { failed: t('Linear was not disconnected.') });
</script>

<template>
  <OpenRow v-model:open="open" name="Linear" :note="connection.data.value?.name">
    <template #icon><LogoMark name="linear" plain :size="18" /></template>
    <template #state><span v-if="state" class="state" :class="state.look">{{ state.label }}</span></template>
    <LoadState :of="connection" failed="The Linear connection could not be loaded." :lines="1">
      <template #default="{ value: now }">
        <div v-if="now.connected" class="row">
          <span class="row-main"><span class="row-title">Account</span></span>
          <span class="row-end"><button type="button" class="btn quiet" aria-label="Disconnect Linear" :disabled="disconnecting.busy()" @click="disconnecting.run()">Disconnect</button></span>
        </div>
        <form v-if="!now.connected || now.ended" class="row row-stacks" aria-label="Linear API key" @submit.prevent="connecting.run()">
          <span class="row-main">
            <span class="row-title">API key</span>
            <span v-if="connecting.error.value" class="row-help linear-wrong" role="alert">{{ connecting.error.value }}</span>
            <span v-else-if="disconnected" class="row-help" role="status">Disconnected. <a class="link reach" :href="KEYS" target="_blank" rel="noopener">Delete key <AppIcon name="external" :size="11" /></a></span>
            <span v-else class="row-help"><a class="link reach" :href="KEYS" target="_blank" rel="noopener">Create key <AppIcon name="external" :size="11" /></a> · Read and write access</span>
          </span>
          <input v-model="key" class="row-end field" type="password" aria-label="API key" placeholder="lin_api_…" autocomplete="off" spellcheck="false">
          <button type="submit" class="btn quiet lead" aria-label="Connect Linear" :disabled="connecting.busy() || !key.trim()">{{ connecting.busy() ? t('Connecting…') : t('Connect') }}</button>
        </form>
      </template>
    </LoadState>
  </OpenRow>
</template>

<style scoped>
.linear-wrong {
  color: var(--err-ink);
}
</style>
