<script setup lang="ts">
// The sign-in with a code: the person enters it on latere.ai, and this dialog
// waits for the answer.
import { computed } from 'vue';
import AppDialog from '../ui/AppDialog.vue';
import CodeToEnter from '../ui/CodeToEnter.vue';
import type { DeviceSignInError, DeviceSignInStatus } from './useDeviceSignIn';
import { t } from '../i18n';

const props = defineProps<{
  status: DeviceSignInStatus;
  userCode: string;
  verificationUri: string;
  verificationUriComplete: string;
  error: DeviceSignInError | '';
}>();
const emit = defineEmits<{ cancel: []; retry: [] }>();

const REASONS = {
  denied: t('Sign-in was denied.'),
  expired: t('The code expired. Try again.'),
  unreachable: t('latere.ai cannot be reached now. Try again.'),
  redirect_unavailable: t('Sign-in by redirect is not available, because Wallfacer is not running on its configured port. Sign in with a device code, or restart Wallfacer when that port is free.'),
  failed: t('Sign-in failed. Try again.'),
} as const;
const reason = computed(() => REASONS[props.error || 'failed']);
</script>

<template>
  <AppDialog open title="Sign in" @close="emit('cancel')">
    <p v-if="status === 'done'" class="device-text">Signed in.</p>
    <p v-else-if="status === 'error'" class="device-text device-error" role="alert">{{ reason }}</p>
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
