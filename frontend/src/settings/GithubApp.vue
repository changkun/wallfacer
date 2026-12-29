<script setup lang="ts">
// The GitHub App that the connection goes through. Most people never change it.
import { computed, reactive, watch } from 'vue';
import type { GitHubApp, GitHubConnection } from '../api/types';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const props = defineProps<{ app: GitHubApp }>();
const emit = defineEmits<{ saved: [connection: GitHubConnection] }>();

const FIELDS: { id: keyof GitHubApp; label: string; help: string; placeholder: string }[] = [
  { id: 'client_id', label: 'Client ID', help: 'From the app settings. Enable Device Flow there.', placeholder: 'Iv23…' },
  { id: 'name', label: 'App name in URL', help: 'The part after /apps/', placeholder: 'wallfacer' },
  { id: 'url', label: 'GitHub Enterprise Server', help: 'Leave empty for github.com', placeholder: 'https://git.example.com' },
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

const saving = useAction(async () => emit('saved', await call('PUT /api/github/app', { body: { ...typed } })), { failed: 'The app was not saved.', inline: true });
function discard() {
  reset();
  saving.clearError();
}
</script>

<template>
  <SettingsCard title="GitHub app">
    <div class="row">
      <span class="row-main"><span class="row-help">Only needed for your own app or GitHub Enterprise Server</span></span>
      <span class="row-end"><a class="btn quiet" :href="form" target="_blank" rel="noopener">Create app <AppIcon name="external" /></a></span>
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
