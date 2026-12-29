<script setup lang="ts">
// Slack, to which goes what the person has not seen. It is connected with the address of an
// app that they make there.
import { ref } from 'vue';
import type { SlackConnection } from '../api/types';
import type { Glyph } from '../lib/labels';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import LogoMark from '../ui/LogoMark.vue';
import { useResource } from '../ui/resource';
import StateGlyph from '../ui/StateGlyph.vue';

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
const stateOf = ({ connected, ended }: SlackConnection): { glyph: Glyph; state: string } => {
  if (ended) return { glyph: 'failed', state: 'Expired' };
  return connected ? { glyph: 'done', state: 'Connected' } : { glyph: 'todo', state: 'Not connected' };
};

/** The steps of the connection are only there for whoever wants one. */
const opened = ref(false);
const address = ref('');
const disconnected = ref(false);
const connecting = useAction(async () => {
  connection.data.value = await call('PUT /api/slack', { body: { address: address.value.trim() } });
  address.value = '';
  opened.value = false;
  disconnected.value = false;
}, { failed: 'Slack was not connected.', inline: true });
const disconnecting = useAction(async () => {
  await call('DELETE /api/slack');
  await connection.reload();
  opened.value = false;
  disconnected.value = true;
}, { failed: 'Slack was not disconnected.' });
</script>

<template>
  <div class="row row-stacks">
    <span class="delivery-place">
      <span class="slack-logo"><LogoMark name="slack" plain :size="20" /></span>
      <span class="row-main">
        <span class="row-title">Slack</span>
        <span v-if="disconnected" class="row-help" role="status">You can also <a class="link" :href="APPS" target="_blank" rel="noopener">delete the app in Slack</a></span>
        <span v-else class="row-help">{{ connection.data.value?.ended ? 'The webhook is no longer valid' : 'After 2 minutes without activity' }}</span>
      </span>
    </span>
    <span class="row-end delivery-end">
      <LoadState :of="connection" failed="The Slack connection could not be loaded." :lines="1">
        <template #default="{ value: now }">
          <span class="delivery-state"><StateGlyph :glyph="stateOf(now).glyph" label="" />{{ stateOf(now).state }}</span>
          <button v-if="!now.connected || now.ended" type="button" class="btn quiet" :aria-expanded="opened" @click="opened = !opened">Connect…</button>
          <button v-if="now.connected" type="button" class="btn quiet" :disabled="disconnecting.busy()" @click="disconnecting.run()">Disconnect</button>
        </template>
      </LoadState>
    </span>
  </div>
  <form v-if="opened" class="row slack-steps" aria-label="Connect Slack" @submit.prevent="connecting.run()">
    <ol>
      <li><a class="btn quiet lead" :href="MAKE" target="_blank" rel="noopener">Create Slack app <AppIcon name="external" :size="14" /></a></li>
      <li>In the app, turn on <strong>Incoming Webhooks</strong> and add one for your direct messages.</li>
      <li>
        <span class="slack-field">
          <input v-model="address" class="field" type="password" aria-label="Webhook URL" placeholder="Webhook URL: https://hooks.slack.com/…" autocomplete="off" spellcheck="false">
          <button type="submit" class="btn sm" :disabled="connecting.busy() || !address.trim()">{{ connecting.busy() ? 'Connecting…' : 'Connect' }}</button>
        </span>
        <span v-if="connecting.error.value" class="row-help slack-wrong" role="alert">{{ connecting.error.value }}</span>
      </li>
    </ol>
  </form>
</template>

<style scoped src="./delivery.css"></style>
<style scoped>
/* As wide as the tiles of the rows around it. */
.slack-logo {
  display: grid;
  place-items: center;
  flex: none;
  width: 28px;
  height: 28px;
}
.slack-steps > ol {
  display: flex;
  flex-direction: column;
  gap: 12px;
  width: 100%;
  margin: 0;
  padding: 0 0 0 calc(28px + var(--gap-row) + 18px);
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.slack-field {
  display: flex;
  gap: 8px;
}
.slack-field > .field {
  flex: 1;
  min-width: 0;
}
.slack-wrong {
  display: block;
  margin-top: 6px;
  color: var(--err-ink);
}
</style>
