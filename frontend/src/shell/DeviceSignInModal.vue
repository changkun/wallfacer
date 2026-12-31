<script setup lang="ts">
// The sign-in with a code: the person enters it on latere.ai, and this dialog
// waits for the answer.
import AppDialog from '../ui/AppDialog.vue';
import CodeToEnter from '../ui/CodeToEnter.vue';
import type { DeviceSignInStatus } from './useDeviceSignIn';
import { t } from '../i18n';

defineProps<{
  status: DeviceSignInStatus;
  userCode: string;
  verificationUri: string;
  verificationUriComplete: string;
  /** Why it failed, as a sentence. */
  error: string;
}>();
const emit = defineEmits<{ cancel: []; retry: [] }>();
</script>

<template>
  <AppDialog open title="Sign in" @close="emit('cancel')">
    <p v-if="status === 'done'" class="device-text">Signed in.</p>
    <p v-else-if="status === 'error'" class="device-text device-error" role="alert">{{ error }}</p>
    <template v-else>
      <p class="device-text">Open latere.ai and enter this code:</p>
      <p class="device-code"><CodeToEnter :code="userCode" /></p>
      <a class="btn" :href="verificationUriComplete || verificationUri" target="_blank" rel="noopener">Open</a>
      <p class="device-waiting" role="status">Waiting for approval…</p>
    </template>
    <template v-if="status !== 'done'" #foot>
      <button type="button" class="btn ghost" @click="emit('cancel')">{{ status === 'error' ? t('Close') : t('Cancel') }}</button>
      <button v-if="status === 'error'" type="button" class="btn" @click="emit('retry')">Retry</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.device-text {
  margin: 0;
  line-height: 1.5;
}
.device-error {
  color: var(--err-ink);
}
.device-code {
  margin: 12px 0;
  padding: 14px;
  text-align: center;
  background: var(--tint-neutral);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
}
.device-waiting {
  margin: 10px 0 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
