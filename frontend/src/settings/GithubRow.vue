<script setup lang="ts">
// The connection to GitHub: the code to enter there, then the account.
import { computed, onScopeDispose, ref, watch } from 'vue';
import type { GitHubConnection } from '../api/types';
import { t } from '../i18n';
import { time } from '../lib/format';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import CodeToEnter from '../ui/CodeToEnter.vue';
import CopyButton from '../ui/CopyButton.vue';
import LoadState from '../ui/LoadState.vue';
import LogoMark from '../ui/LogoMark.vue';
import OpenRow from '../ui/OpenRow.vue';
import { useResource } from '../ui/resource';
import GithubApp from './GithubApp.vue';

const open = defineModel<boolean>('open', { default: false });
const connection = useResource((signal) => call('GET /api/github', { signal }));

/** What came of the last code, or of disconnecting. */
const after = ref<'' | 'no_answer' | 'disconnected'>('');
function show(now: GitHubConnection) { connection.data.value = now; }
const state = computed(() => {
  const now = connection.data.value;
  if (!now) return connection.error.value ? { look: 'state-warn', label: t('Not loaded') } : undefined;
  if (now.code) return { look: 'state-run', label: t('Connecting') };
  if (now.ended) return { look: 'state-warn', label: t('Expired') };
  return now.login ? { look: 'state-ok', label: t('Connected') } : undefined;
});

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

const connecting = useAction(async () => show(await call('POST /api/github/connect')), { failed: t('GitHub was not connected.'), inline: true });
async function forget() {
  await call('DELETE /api/github');
  await connection.reload();
}
const canceling = useAction(async () => { after.value = ''; await forget(); after.value = ''; }, { failed: t('The sign-in was not cancelled.') });
const disconnecting = useAction(async () => { await forget(); after.value = 'disconnected'; }, { failed: t('GitHub was not disconnected.') });
</script>

<template>
  <OpenRow v-model:open="open" name="GitHub" :note="connection.data.value?.login && `@${connection.data.value.login}`">
    <template #icon><LogoMark name="github" plain :size="18" /></template>
    <template #state><span v-if="state" class="state" :class="state.look">{{ state.label }}</span></template>
    <LoadState :of="connection" failed="The GitHub connection could not be loaded." :lines="1">
      <template #default="{ value: now }">
        <div v-if="now.code" class="row row-stacks">
          <span class="row-main">
            <CodeToEnter :code="now.code.code" />
            <span class="row-help" role="status">Enter this code on GitHub. Valid until {{ time(now.code.expires_at) }}.</span>
          </span>
          <span class="row-end">
            <button type="button" class="btn quiet" :disabled="canceling.busy()" @click="canceling.run()">Cancel</button>
            <CopyButton :text="now.code.code" label="Copy code" />
            <a class="btn sm" :href="now.code.url" target="_blank" rel="noopener" aria-label="Open GitHub">Open <AppIcon name="external" /></a>
          </span>
        </div>
        <div v-else-if="now.login && !now.ended" class="row">
          <span class="row-main"><span class="row-title">Account</span></span>
          <span class="row-end">
            <a class="btn quiet" :href="now.repositories_url" target="_blank" rel="noopener">Repositories <AppIcon name="external" /></a>
            <button type="button" class="btn quiet" aria-label="Disconnect GitHub" :disabled="disconnecting.busy()" @click="disconnecting.run()">Disconnect</button>
          </span>
        </div>
        <div v-else class="row">
          <span class="row-main">
            <span class="row-title">Account</span>
            <span v-if="connecting.error.value" class="row-help github-wrong" role="alert">{{ connecting.error.value }}</span>
            <span v-else-if="after === 'no_answer'" class="row-help" role="status">The code expired or was rejected.</span>
            <span v-else-if="after === 'disconnected'" class="row-help" role="status">
              Disconnected. <a class="link" :href="now.forget_url" target="_blank" rel="noopener">Remove app <AppIcon name="external" :size="11" /></a>
            </span>
            <span v-else-if="!now.available" class="row-help">Needs a GitHub app</span>
          </span>
          <span v-if="now.available" class="row-end">
            <button type="button" class="btn quiet lead" :aria-label="now.ended ? t('Reconnect GitHub') : t('Connect GitHub')" :disabled="connecting.busy()" @click="connecting.run()">{{ now.ended ? t('Reconnect') : t('Connect') }}</button>
          </span>
        </div>
        <GithubApp :app="now.app" @saved="show" />
      </template>
    </LoadState>
  </OpenRow>
</template>

<style scoped>
.github-wrong {
  color: var(--err-ink);
}
</style>
