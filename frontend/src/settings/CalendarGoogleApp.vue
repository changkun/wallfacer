<script setup lang="ts">
// The app at Google through which an account is connected. Wallfacer has none of its own.
import { computed, reactive, ref, watch } from 'vue';
import type { GoogleAppSettings } from '../api/types';
import { t } from '../i18n';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import OpenRow from '../ui/OpenRow.vue';

const props = defineProps<{ app: GoogleAppSettings; reload: () => Promise<void> }>();

const open = ref(false);
const typed = reactive({ client_id: '', client_secret: '' });
const reset = () => Object.assign(typed, { client_id: props.app.client_id ?? '', client_secret: '' });
watch(() => props.app.client_id, reset, { immediate: true });
const changed = computed(() => typed.client_id.trim() !== (props.app.client_id ?? '') || typed.client_secret.trim() !== '');

const saving = useAction(async () => {
  await call('PUT /api/calendars/google/app', { body: { ...typed } });
  typed.client_secret = '';
  await props.reload();
}, { failed: t('The app was not saved.'), inline: true });
function discard() {
  reset();
  saving.clearError();
}
</script>

<template>
  <OpenRow v-model:open="open" name="Own app" note="Google">
    <template #state><span v-if="changed && !open" class="state state-warn">Not saved</span></template>
    <p class="row row-help"><span><a class="link reach" href="https://console.cloud.google.com/auth/clients" target="_blank" rel="noopener" aria-label="Create client at Google">Create client <AppIcon name="external" :size="11" /></a> · <RouterLink class="link reach" to="/docs/guide/calendars#a-google-account">Steps</RouterLink></span></p>
    <label class="row row-field">
      <span class="row-main"><span class="row-title">Client ID</span></span>
      <input v-model="typed.client_id" class="row-end field" type="text" aria-label="Client ID" placeholder="….apps.googleusercontent.com" autocomplete="off" spellcheck="false">
    </label>
    <label class="row row-field">
      <span class="row-main"><span class="row-title">Secret</span></span>
      <input v-model="typed.client_secret" class="row-end field" type="password" aria-label="Client secret" :placeholder="app.has_secret ? t('Saved') : t('Not set')" autocomplete="off" spellcheck="false">
    </label>
    <footer v-if="changed" class="card-foot">
      <span class="calendar-app__wrong"><span v-if="saving.error.value" role="alert">{{ saving.error.value }}</span></span>
      <button type="button" class="btn quiet" :disabled="saving.busy()" @click="discard">Discard</button>
      <button type="button" class="btn sm" :disabled="saving.busy()" @click="saving.run()">{{ saving.busy() ? t('Saving…') : t('Save') }}</button>
    </footer>
  </OpenRow>
</template>

<style scoped>
.calendar-app__wrong {
  flex: 1;
  color: var(--err-ink);
  font-size: var(--fs-sm);
  line-height: 1.45;
}
</style>
