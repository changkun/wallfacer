<script setup lang="ts">
// The app at Google through which an account is connected. Wallfacer has none of its own.
import { computed, reactive, watch } from 'vue';
import { api } from '../api/client';
import type { GoogleAppSettings } from '../api/types';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const props = defineProps<{ app: GoogleAppSettings; reload: () => Promise<void> }>();

const typed = reactive({ client_id: '', client_secret: '' });
const reset = () => Object.assign(typed, { client_id: props.app.client_id ?? '', client_secret: '' });
watch(() => props.app.client_id, reset, { immediate: true });
const changed = computed(() => typed.client_id.trim() !== (props.app.client_id ?? '') || typed.client_secret.trim() !== '');

const saving = useAction(async () => {
  await api('PUT', '/api/calendars/google/app', { ...typed });
  typed.client_secret = '';
  await props.reload();
}, { failed: 'The app was not saved.', inline: true });
function discard() {
  reset();
  saving.clearError();
}
</script>

<template>
  <SettingsCard title="App at Google">
    <div class="row">
      <span class="row-main">
        <span class="row-help">
          Only for a Google account. Create a client of the type Desktop app and switch on the Google Calendar API for its project.
          While the app is in testing, Google ends each connection after 7 days; publish the app to keep them.
        </span>
      </span>
      <span class="row-end"><a class="btn quiet" href="https://console.cloud.google.com/auth/clients" target="_blank" rel="noopener">Create a client <AppIcon name="external" /></a></span>
    </div>
    <label class="row row-stacks">
      <span class="row-main"><span class="row-title">Client ID</span></span>
      <input v-model="typed.client_id" class="row-end field" type="text" aria-label="Client ID" placeholder="….apps.googleusercontent.com" autocomplete="off" spellcheck="false">
    </label>
    <label class="row row-stacks">
      <span class="row-main"><span class="row-title">Client secret</span></span>
      <input v-model="typed.client_secret" class="row-end field" type="password" aria-label="Client secret" :placeholder="app.has_secret ? 'Saved' : 'Not set'" autocomplete="off" spellcheck="false">
    </label>
    <template v-if="changed" #foot>
      <span class="calendar-app__wrong"><span v-if="saving.error.value" role="alert">{{ saving.error.value }}</span></span>
      <button type="button" class="btn quiet" :disabled="saving.busy()" @click="discard">Discard</button>
      <button type="button" class="btn sm" :disabled="saving.busy()" @click="saving.run()">{{ saving.busy() ? 'Saving…' : 'Save' }}</button>
    </template>
  </SettingsCard>
</template>

<style scoped>
.calendar-app__wrong {
  flex: 1;
  color: var(--err-ink);
  font-size: var(--fs-sm);
  line-height: 1.45;
}
</style>
