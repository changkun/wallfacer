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

const FIELDS: { id: keyof GitHubApp; label: string; about?: string; placeholder: string }[] = [
  { id: 'client_id', label: 'Client ID', placeholder: 'Iv23…' },
  { id: 'name', label: 'Name', about: 'The name in the URL of the app', placeholder: 'wallfacer' },
  { id: 'url', label: 'Server', about: 'GitHub Enterprise Server', placeholder: 'https://github.com' },
];

/** GitHub's form for a new app has no way to switch this on for the person. */
const FLOW = 'Of an app with device flow enabled';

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
    <template #state><a class="btn quiet" :href="form" target="_blank" rel="noopener" aria-label="Create a GitHub app">Create <AppIcon name="external" /></a></template>
    <label v-for="f in FIELDS" :key="f.id" class="row row-stacks">
      <span class="row-main">
        <span class="row-title" :title="f.about">{{ f.label }}</span>
        <span v-if="f.id === 'client_id'" class="row-help">{{ FLOW }}</span>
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
