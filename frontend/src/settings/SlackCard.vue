<script setup lang="ts">
// Slack, to which goes what the person has not seen: the address of an app that they make
// there, then whether it still takes messages.
import { ref } from 'vue';
import { api } from '../api/client';
import type { SlackConnection } from '../api/types';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';

// Slack makes the app that this describes. It may only post where the person lets it.
const APP = {
  display_information: { name: 'Wallfacer', description: 'What needs you while you are away from your computer', background_color: '#14284b' },
  features: { bot_user: { display_name: 'Wallfacer', always_online: false } },
  oauth_config: { scopes: { bot: ['incoming-webhook'] } },
};
const MAKE = `https://api.slack.com/apps?new_app=1&manifest_json=${encodeURIComponent(JSON.stringify(APP))}`;
/** Where the person deletes the app. */
const APPS = 'https://api.slack.com/apps';

const connection = useResource((signal) => api<SlackConnection>('GET', '/api/slack', undefined, signal));

const address = ref('');
const disconnected = ref(false);
const connecting = useAction(async () => {
  connection.data.value = await api<SlackConnection>('PUT', '/api/slack', { address: address.value.trim() });
  address.value = '';
  disconnected.value = false;
}, { failed: 'Slack is not connected.', inline: true });
const disconnecting = useAction(async () => {
  await api('DELETE', '/api/slack');
  await connection.reload();
  disconnected.value = true;
}, { failed: 'Slack is still connected.' });
</script>

<template>
  <LoadState :of="connection" failed="The connection to Slack could not be read.">
    <template #default="{ value: now }">
      <SettingsCard title="Slack, while you are away">
        <template #state>
          <span v-if="now.ended" class="state state-warn">Ended</span>
          <span v-else class="state" :class="now.connected ? 'state-ok' : 'state-neutral'">{{ now.connected ? 'Connected' : 'Not connected' }}</span>
        </template>
        <div class="row row-stacks">
          <span class="row-main">
            <span class="row-help">{{ now.ended
              ? 'Slack no longer takes messages at this address. Enter another one to go on.'
              : 'Gets a notification, with its title and text, when nobody has used Wallfacer for two minutes.' }}</span>
          </span>
          <span v-if="now.connected" class="row-end"><button type="button" class="btn quiet" :disabled="disconnecting.busy()" @click="disconnecting.run()">Disconnect</button></span>
          <span v-else class="row-end"><a class="btn quiet" :href="MAKE" target="_blank" rel="noopener">Make the app in Slack <AppIcon name="external" /></a></span>
        </div>
        <form v-if="!now.connected || now.ended" class="row row-stacks" aria-label="Webhook of Slack" @submit.prevent="connecting.run()">
          <span class="row-main">
            <span class="row-title">Webhook address</span>
            <span v-if="connecting.error.value" class="row-help slack-wrong" role="alert">{{ connecting.error.value }}</span>
            <span v-else-if="disconnected" class="row-help" role="status">Disconnected here. <a class="link" :href="APPS" target="_blank" rel="noopener">Delete the app in Slack</a> too, if you no longer need it.</span>
            <span v-else class="row-help">In the app, switch on Incoming Webhooks and add one that posts to your own name.</span>
          </span>
          <input v-model="address" class="row-end field" type="password" aria-label="Webhook address" placeholder="https://hooks.slack.com/…" autocomplete="off" spellcheck="false">
          <button type="submit" class="btn sm" :disabled="connecting.busy() || !address.trim()">{{ connecting.busy() ? 'Trying…' : 'Connect' }}</button>
        </form>
      </SettingsCard>
    </template>
  </LoadState>
</template>

<style scoped>
.slack-wrong {
  color: var(--err-ink);
}
</style>
