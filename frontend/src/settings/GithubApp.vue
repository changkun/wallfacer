<script setup lang="ts">
// The GitHub App that the connection goes through. Most people never change it.
import { computed, reactive, watch } from 'vue';
import { api } from '../api/client';
import type { GitHubApp, GitHubConnection } from '../api/types';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const props = defineProps<{ app: GitHubApp }>();
const emit = defineEmits<{ saved: [connection: GitHubConnection] }>();

const FIELDS: { id: keyof GitHubApp; label: string; help: string; placeholder: string }[] = [
  { id: 'client_id', label: 'Client ID', help: 'From the settings of the app on GitHub. The device flow has to be switched on there.', placeholder: 'Iv23…' },
  { id: 'name', label: 'Name in its address', help: 'What follows /apps/ in the address of the app. It leads to the page where you choose repositories.', placeholder: 'wallfacer' },
  { id: 'url', label: 'GitHub Enterprise Server', help: 'The address of the server. Leave it empty for github.com.', placeholder: 'https://git.example.com' },
];

const typed = reactive({ ...props.app });
const reset = () => Object.assign(typed, props.app);
watch(() => props.app, reset);
const changed = computed(() => FIELDS.some((f) => typed[f.id].trim() !== props.app[f.id]));

/** GitHub's form for a new app, filled in with what wallfacer needs. */
const form = computed(() => `${typed.url.trim().replace(/\/+$/, '') || 'https://github.com'}/settings/apps/new?${new URLSearchParams({
  name: 'My Wallfacer', url: 'https://github.com/changkun/wallfacer', public: 'false', webhook_active: 'false',
  contents: 'write', issues: 'read', pull_requests: 'write', actions: 'write', checks: 'read', statuses: 'read', deployments: 'read',
})}`);

const saving = useAction(async () => emit('saved', await api<GitHubConnection>('PUT', '/api/github/app', { ...typed })), { failed: 'The app was not saved.', inline: true });
function discard() {
  reset();
  saving.clearError();
}
</script>

<template>
  <SettingsCard title="App on GitHub">
    <div class="row">
      <span class="row-main"><span class="row-help">Only for an app of your own, or for a GitHub Enterprise Server. Another app needs a new connection.</span></span>
      <span class="row-end"><a class="btn quiet" :href="form" target="_blank" rel="noopener">Register an app <AppIcon name="external" /></a></span>
    </div>
    <label v-for="f in FIELDS" :key="f.id" class="row row-stacks">
      <span class="row-main">
        <span class="row-title">{{ f.label }}</span>
        <span class="row-help">{{ f.help }}</span>
      </span>
      <input v-model="typed[f.id]" class="row-end field" type="text" :aria-label="f.label" :placeholder="f.placeholder" autocomplete="off" spellcheck="false">
    </label>
    <template v-if="changed" #foot>
      <span class="github-app__wrong"><span v-if="saving.error.value" role="alert">{{ saving.error.value }}</span></span>
      <button type="button" class="btn quiet" :disabled="saving.busy()" @click="discard">Discard</button>
      <button type="button" class="btn sm" :disabled="saving.busy()" @click="saving.run()">{{ saving.busy() ? 'Saving…' : 'Save' }}</button>
    </template>
  </SettingsCard>
</template>

<style scoped>
.github-app__wrong {
  flex: 1;
  color: var(--err-ink);
  font-size: var(--fs-sm);
  line-height: 1.45;
}
</style>
