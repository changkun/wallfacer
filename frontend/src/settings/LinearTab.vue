<script setup lang="ts">
// The connection to Linear: the key of the person, then whose it is.
import { ref } from 'vue';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';

/** Where a person makes a key, and deletes it. */
const KEYS = 'https://linear.app/settings/account/security';

const workspace = useOpenWorkspaceStore();
const connection = useResource((signal) => call('GET /api/linear', { signal }));

const key = ref('');
const disconnected = ref(false);
const connecting = useAction(async () => {
  connection.data.value = await call('PUT /api/linear', { body: { key: key.value.trim() } });
  key.value = '';
  disconnected.value = false;
  await workspace.load(); // which says whether a task can begin with an issue
}, { failed: 'Linear was not connected.', inline: true });
const disconnecting = useAction(async () => {
  await call('DELETE /api/linear');
  await Promise.all([connection.reload(), workspace.load()]);
  disconnected.value = true;
}, { failed: 'Linear was not disconnected.' });
</script>

<template>
  <LoadState :of="connection" failed="The Linear connection could not be loaded.">
    <template #default="{ value: now }">
      <SettingsCard title="Account">
        <template #state>
          <span v-if="now.ended" class="state state-warn">Expired</span>
          <span v-else class="state" :class="now.connected ? 'state-ok' : 'state-neutral'">{{ now.connected ? 'Connected' : 'Not connected' }}</span>
        </template>

        <div v-if="now.connected" class="row row-stacks">
          <span class="row-main">
            <span class="row-title">{{ now.name }}</span>
            <span class="row-help">{{ now.ended ? 'This key is no longer valid. Enter a new one.' : 'Shows and closes issues as you. Agents have no access to the key.' }}</span>
          </span>
          <span class="row-end"><button type="button" class="btn quiet" :disabled="disconnecting.busy()" @click="disconnecting.run()">Disconnect</button></span>
        </div>

        <form v-if="!now.connected || now.ended" class="row row-stacks" aria-label="Linear API key" @submit.prevent="connecting.run()">
          <span class="row-main">
            <span class="row-title">API key</span>
            <span v-if="connecting.error.value" class="row-help linear-wrong" role="alert">{{ connecting.error.value }}</span>
            <span v-else-if="disconnected" class="row-help" role="status">Disconnected. You can also <a class="link" :href="KEYS" target="_blank" rel="noopener">delete the key in Linear</a>.</span>
            <span v-else class="row-help"><a class="link" :href="KEYS" target="_blank" rel="noopener">Create a key in Linear <AppIcon name="external" :size="11" /></a> with read and write access.</span>
          </span>
          <input v-model="key" class="row-end field" type="password" aria-label="API key" placeholder="lin_api_…" autocomplete="off" spellcheck="false">
          <button type="submit" class="btn sm" :disabled="connecting.busy() || !key.trim()">{{ connecting.busy() ? 'Connecting…' : 'Connect' }}</button>
        </form>
      </SettingsCard>
    </template>
  </LoadState>
</template>

<style scoped>
.linear-wrong {
  color: var(--err-ink);
}
</style>
