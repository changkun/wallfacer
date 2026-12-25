<script setup lang="ts">
// The sign-in with a code: the person enters it on latere.ai, and this dialog
// waits for the answer.
import { computed } from 'vue';
import { useT } from '../i18n';
import AppDialog from '../ui/AppDialog.vue';
import type { DeviceSignInError, DeviceSignInStatus } from './useDeviceSignIn';

const props = defineProps<{
  status: DeviceSignInStatus;
  userCode: string;
  verificationUri: string;
  verificationUriComplete: string;
  error: DeviceSignInError | '';
}>();
const emit = defineEmits<{ cancel: []; retry: [] }>();

const t = useT();
const REASONS = {
  denied: 'auth.device.error.denied',
  expired: 'auth.device.error.expired',
  unreachable: 'auth.device.error.unreachable',
  redirect_unavailable: 'auth.redirect_unavailable',
  failed: 'auth.device.error.generic',
} as const;
const reason = computed(() => t(REASONS[props.error || 'failed']));
</script>

<template>
  <AppDialog open :title="t('auth.device.title')" @close="emit('cancel')">
    <p v-if="status === 'done'" class="device-text">{{ t('auth.device.success') }}</p>
    <p v-else-if="status === 'error'" class="device-text device-error" role="alert">{{ reason }}</p>
    <template v-else>
      <p class="device-text">{{ t('auth.device.step') }}</p>
      <div class="device-code">{{ userCode }}</div>
      <a class="btn" :href="verificationUriComplete || verificationUri" target="_blank" rel="noopener">{{ t('auth.device.open') }}</a>
      <p class="device-waiting" role="status">{{ t('auth.device.waiting') }}</p>
    </template>
    <template v-if="status !== 'done'" #foot>
      <button type="button" class="btn ghost" @click="emit('cancel')">{{ t(status === 'error' ? 'auth.device.close' : 'auth.device.cancel') }}</button>
      <button v-if="status === 'error'" type="button" class="btn" @click="emit('retry')">{{ t('auth.device.retry') }}</button>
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
  font: var(--fw-strong) 26px / 1 var(--font-sans);
  font-variant-numeric: tabular-nums slashed-zero;
  letter-spacing: 0.08em;
  text-align: center;
  background: var(--bg-sunk);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  /* One press selects the whole code. */
  user-select: all;
}
.device-waiting {
  margin: 10px 0 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
