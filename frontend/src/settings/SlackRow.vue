<script setup lang="ts">
// Slack, to which goes what the person has not seen. It is connected with the address of an
// app that they make there.
import { computed, ref } from 'vue';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import LogoMark from '../ui/LogoMark.vue';
import OpenRow from '../ui/OpenRow.vue';
import { useResource } from '../ui/resource';

// Slack makes the app that this describes. It may only post where the person lets it.
const APP = {
  display_information: { name: 'Wallfacer', description: 'Notifications while you are away', background_color: '#14284b' },
  features: { bot_user: { display_name: 'Wallfacer', always_online: false } },
  oauth_config: { scopes: { bot: ['incoming-webhook'] } },
};
const MAKE = `https://api.slack.com/apps?new_app=1&manifest_json=${encodeURIComponent(JSON.stringify(APP))}`;
/** Where the person deletes the app. */
const APPS = 'https://api.slack.com/apps';

const connection = useResource((signal) => call('GET /api/slack', { signal }));
const state = computed(() => {
  const now = connection.data.value;
  if (!now) return connection.error.value ? { look: 'state-warn', label: t('Not loaded') } : undefined;
  if (now.ended) return { look: 'state-warn', label: t('Expired') };
  return now.connected ? { look: 'state-ok', label: t('Connected') } : undefined;
});

const address = ref('');
const disconnected = ref(false);
const connecting = useAction(async () => {
  connection.data.value = await call('PUT /api/slack', { body: { address: address.value.trim() } });
  address.value = '';
  disconnected.value = false;
}, { failed: t('Slack was not connected.'), inline: true });
const disconnecting = useAction(async () => {
  await call('DELETE /api/slack');
  await connection.reload();
  disconnected.value = true;
}, { failed: t('Slack was not disconnected.') });
</script>

<template>
  <OpenRow name="Slack">
    <template #icon><LogoMark name="slack" plain :size="18" /></template>
    <template #state><span v-if="state" class="state" :class="state.look">{{ state.label }}</span></template>
    <LoadState :of="connection" failed="The Slack connection could not be loaded." :lines="1">
      <template #default="{ value: now }">
        <div v-if="now.connected" class="row">
          <span class="row-main"><span class="row-title">Webhook</span></span>
          <span class="row-end"><button type="button" class="btn quiet" aria-label="Disconnect Slack" :disabled="disconnecting.busy()" @click="disconnecting.run()">Disconnect</button></span>
        </div>
        <template v-if="!now.connected || now.ended">
          <div class="row">
            <span class="row-main">
              <span class="row-title">App</span>
              <span v-if="disconnected" class="row-help" role="status">Disconnected. <a class="link reach" :href="APPS" target="_blank" rel="noopener">Delete app <AppIcon name="external" :size="11" /></a></span>
              <span v-else class="row-help">In the app, turn on <strong>Incoming Webhooks</strong> and add one for your direct messages.</span>
            </span>
            <a class="btn quiet lead" :href="MAKE" target="_blank" rel="noopener">Create app <AppIcon name="external" :size="14" /></a>
          </div>
          <form class="row row-stacks" aria-label="Connect Slack" @submit.prevent="connecting.run()">
            <span class="row-main">
              <span class="row-title">Webhook URL</span>
              <span v-if="connecting.error.value" class="row-help slack-wrong" role="alert">{{ connecting.error.value }}</span>
            </span>
            <input v-model="address" class="row-end field" type="password" aria-label="Webhook URL" placeholder="https://hooks.slack.com/…" autocomplete="off" spellcheck="false">
            <button type="submit" class="btn quiet lead" aria-label="Connect Slack" :disabled="connecting.busy() || !address.trim()">{{ connecting.busy() ? t('Connecting…') : t('Connect') }}</button>
          </form>
        </template>
      </template>
    </LoadState>
  </OpenRow>
</template>

<style scoped>
.slack-wrong {
  color: var(--err-ink);
}
</style>
