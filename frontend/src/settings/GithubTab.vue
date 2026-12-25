<script setup lang="ts">
// The connection to GitHub: the code to enter there, then the account.
import { onScopeDispose, ref, watch } from 'vue';
import { api } from '../api/client';
import type { GitHubConnection } from '../api/types';
import { time } from '../lib/format';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import CodeToEnter from '../ui/CodeToEnter.vue';
import CopyButton from '../ui/CopyButton.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import GithubApp from './GithubApp.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const connection = useResource((signal) => api<GitHubConnection>('GET', '/api/github', undefined, signal));

/** What came of the last code, or of disconnecting. */
const after = ref<'' | 'no_answer' | 'disconnected'>('');
function show(now: GitHubConnection) { connection.data.value = now; }

// Only the server learns from GitHub that the code was entered.
const ASK_MS = 2000;
let next: ReturnType<typeof setTimeout> | undefined;
watch([connection.data, connection.loading], ([now, loading], [before]) => {
  clearTimeout(next);
  if (now?.code && !loading) next = setTimeout(() => { void connection.reload(); }, ASK_MS);
  if (now?.code || now?.login) after.value = '';
  else if (before?.code && now && after.value !== 'disconnected') after.value = 'no_answer';
});
onScopeDispose(() => clearTimeout(next));

const connecting = useAction(async () => show(await api<GitHubConnection>('POST', '/api/github/connect')), { failed: 'GitHub is not connected.', inline: true });
async function forget() {
  await api('DELETE', '/api/github');
  await connection.reload();
}
const canceling = useAction(async () => { after.value = ''; await forget(); after.value = ''; }, { failed: 'The code is still waited for.' });
const disconnecting = useAction(async () => { await forget(); after.value = 'disconnected'; }, { failed: 'GitHub is still connected.' });
</script>

<template>
  <LoadState :of="connection" failed="The connection to GitHub could not be read.">
    <template #default="{ value: now }">
      <SettingsCard title="GitHub">
        <template #state>
          <span v-if="now.ended" class="pill pill-warn">Ended</span>
          <span v-else class="pill" :class="now.login ? 'pill-ok' : 'pill-neutral'">{{ now.login ? 'Connected' : 'Not connected' }}</span>
        </template>

        <div v-if="now.code" class="row row-stacks">
          <span class="row-main">
            <CodeToEnter :code="now.code.code" />
            <span class="row-help" role="status">Enter this code on GitHub. It is valid until {{ time(now.code.expires_at) }}.</span>
          </span>
          <span class="row-end">
            <button type="button" class="btn quiet" :disabled="canceling.busy()" @click="canceling.run()">Cancel</button>
            <CopyButton :text="now.code.code" label="Copy the code" />
            <a class="btn sm" :href="now.code.url" target="_blank" rel="noopener">Open GitHub <AppIcon name="external" /></a>
          </span>
        </div>

        <div v-else-if="now.login && !now.ended" class="row row-stacks">
          <span class="row-main">
            <span class="row-title">@{{ now.login }}</span>
            <span class="row-help">Wallfacer reaches the repositories that you chose on GitHub, and acts there under your name. Agents do not get the connection.</span>
          </span>
          <span class="row-end">
            <button type="button" class="btn quiet" :disabled="disconnecting.busy()" @click="disconnecting.run()">Disconnect</button>
            <a class="btn quiet" :href="now.repositories_url" target="_blank" rel="noopener">Choose repositories <AppIcon name="external" /></a>
          </span>
        </div>

        <div v-else class="row">
          <span class="row-main">
            <span class="row-title">{{ now.ended ? `@${now.login}` : 'Pull requests and checks on GitHub' }}</span>
            <span v-if="connecting.error.value" class="row-help github-wrong" role="alert">{{ connecting.error.value }}</span>
            <span v-else-if="now.ended" class="row-help">GitHub no longer accepts this connection. Connect again to go on.</span>
            <span v-else-if="after === 'no_answer'" class="row-help" role="status">The code was refused, or not entered in time.</span>
            <span v-else-if="after === 'disconnected'" class="row-help" role="status">
              Disconnected here. <a class="link" :href="now.forget_url" target="_blank" rel="noopener">Remove the app on GitHub</a> too, if you no longer need it.
            </span>
            <span v-else-if="now.available" class="row-help">Connect your account once. You need no other sign-in for it.</span>
            <span v-else class="row-help">Wallfacer has no app of its own on GitHub yet. Enter the client ID of one below to connect.</span>
          </span>
          <span v-if="now.available" class="row-end">
            <button type="button" class="btn sm" :disabled="connecting.busy()" @click="connecting.run()">{{ now.ended ? 'Connect again' : 'Connect' }}</button>
          </span>
        </div>
      </SettingsCard>
      <GithubApp :app="now.app" @saved="show" />
    </template>
  </LoadState>
</template>

<style scoped>
.github-wrong {
  color: var(--err-ink);
}
</style>
