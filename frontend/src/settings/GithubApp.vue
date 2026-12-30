<script setup lang="ts">
// The GitHub App that the connection goes through, where the person has one of their own.
import { computed, reactive, ref, watch } from 'vue';
import type { GitHubApp, GitHubConnection } from '../api/types';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import OpenRow from '../ui/OpenRow.vue';

const props = defineProps<{ app: GitHubApp }>();
const emit = defineEmits<{ saved: [connection: GitHubConnection] }>();

const FIELDS: { id: keyof GitHubApp; label: string; about?: string; placeholder: string }[] = [
  { id: 'client_id', label: t('Client ID'), placeholder: 'Iv23…' },
  { id: 'name', label: t('Name'), about: t('The name in the URL of the app'), placeholder: 'wallfacer' },
  { id: 'url', label: t('Server'), about: 'GitHub Enterprise Server', placeholder: 'https://github.com' },
];

const open = ref(false);
const typed = reactive({ ...props.app });
const reset = () => Object.assign(typed, props.app);
watch(() => props.app, reset);
const changed = computed(() => FIELDS.some((f) => typed[f.id].trim() !== props.app[f.id]));

/** GitHub's form for a new app, filled in with what wallfacer needs. */
const form = computed(() => `${typed.url.trim().replace(/\/+$/, '') || 'https://github.com'}/settings/apps/new?${new URLSearchParams({
  name: 'My Wallfacer', url: 'https://github.com/changkun/wallfacer', public: 'false', webhook_active: 'false',
  contents: 'write', issues: 'read', pull_requests: 'write', actions: 'write', checks: 'read', statuses: 'read', deployments: 'read',
})}`);

const saving = useAction(async () => emit('saved', await call('PUT /api/github/app', { body: { ...typed } })), { failed: t('The app was not saved.'), inline: true });
function discard() {
  reset();
  saving.clearError();
}
</script>

<template>
  <OpenRow v-model:open="open" name="Own app" :note="app.client_id && app.name">
    <template #state><span v-if="changed && !open" class="state state-warn">Not saved</span></template>
    <!-- GitHub's form for a new app has no way to switch the flow on for the person. -->
    <p class="row row-help"><span><a class="link reach" :href="form" target="_blank" rel="noopener" aria-label="Create app on GitHub">Create app <AppIcon name="external" :size="11" /></a> · Enable device flow</span></p>
    <label v-for="f in FIELDS" :key="f.id" class="row row-field">
      <span class="row-main"><span class="row-title" :title="f.about">{{ f.label }}</span></span>
      <input v-model="typed[f.id]" class="row-end field" type="text" :aria-label="f.label" :placeholder="f.placeholder" autocomplete="off" spellcheck="false">
    </label>
    <footer v-if="changed" class="card-foot">
      <span class="github-app__wrong"><span v-if="saving.error.value" role="alert">{{ saving.error.value }}</span></span>
      <button type="button" class="btn quiet" :disabled="saving.busy()" @click="discard">Discard</button>
      <button type="button" class="btn sm" :disabled="saving.busy()" @click="saving.run()">{{ saving.busy() ? t('Saving…') : t('Save') }}</button>
    </footer>
  </OpenRow>
</template>

<style scoped>
.github-app__wrong {
  flex: 1;
  color: var(--err-ink);
  font-size: var(--fs-sm);
  line-height: 1.45;
}
</style>
