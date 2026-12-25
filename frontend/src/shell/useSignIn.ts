// The one way to sign in, for every control that offers it: with a code where
// the server supports that, else by a redirect to latere.ai. Where neither
// works, the dialog says why. The server keeps one sign-in at a time, so
// starting a second one ends the first.
import { computed, watch } from 'vue';

import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useDeviceSignIn } from './useDeviceSignIn';

// doneDisplayMs is how long the modal shows the success state before it closes.
const doneDisplayMs = 1200;

export function useSignIn() {
  const auth = useAuthStore();
  const config = useConfigStore();
  const device = useDeviceSignIn();

  // The server reports in /api/config whether the browser redirect behind
  // /login can complete on this instance; it cannot when the server is bound
  // to a port its redirect URL does not name (a second instance on one
  // machine). An absent flag reads as available.
  const redirectEnabled = computed(() => config.server?.auth_redirect_enabled !== false);

  function start() {
    void device.loginOrFallback(redirectEnabled.value ? auth.login : device.failRedirectUnavailable);
  }

  watch(device.status, async (s) => {
    if (s === 'done') {
      await auth.fetchMe();
      window.setTimeout(() => device.reset(), doneDisplayMs);
    }
  });

  // The modal is up from the moment there is a code or a terminal state to
  // show; while /start is in flight there is nothing to render yet.
  const modalOpen = computed(() => device.status.value !== 'idle' && device.status.value !== 'starting');
  const modalProps = computed(() => ({
    status: device.status.value,
    userCode: device.userCode.value,
    verificationUri: device.verificationUri.value,
    verificationUriComplete: device.verificationUriComplete.value,
    error: device.error.value,
  }));

  return {
    start,
    cancel: device.cancel,
    redirectEnabled,
    failRedirectUnavailable: device.failRedirectUnavailable,
    modalOpen,
    modalProps,
  };
}
