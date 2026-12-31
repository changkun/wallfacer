// The sign-in with a code (RFC 8628): asks the server for one, then for the
// answer until the person has confirmed it on latere.ai. useSignIn adds what
// happens after it and where there is no such sign-in.
import { ref } from 'vue';

import { ApiError } from '../api/client';
import { fromServer, t } from '../i18n';
import type { DevicePollResponse, DeviceStartResponse } from '../api/types';
import { call } from '../stores/call';

// idle: nothing in flight. starting: /start in flight. pending: waiting for the
// user to approve. done: signed in. error: denied/expired/failed.
export type DeviceSignInStatus = 'idle' | 'starting' | 'pending' | 'done' | 'error';

// pollIntervalMs is the cadence for the local /poll endpoint (cheap, same
// origin); the backend owns the slower upstream device-token polling.
const pollIntervalMs = 2000;

export function useDeviceSignIn() {
  const status = ref<DeviceSignInStatus>('idle');
  const userCode = ref('');
  const verificationUri = ref('');
  const verificationUriComplete = ref('');
  /** Why the sign-in ended without an account, as a sentence. */
  const error = ref('');

  let poller: number | undefined;

  function stopPolling() {
    if (poller !== undefined) {
      window.clearInterval(poller);
      poller = undefined;
    }
  }

  function fail(why: string) {
    stopPolling();
    error.value = why || t('Sign-in failed. Try again.');
    status.value = 'error';
  }

  function reset() {
    stopPolling();
    status.value = 'idle';
    userCode.value = '';
    verificationUri.value = '';
    verificationUriComplete.value = '';
    error.value = '';
  }

  // start begins the device flow. Returns true when it started (the caller
  // shows the modal) and false when latere.ai gives Wallfacer no code, signaling
  // the caller to fall back to the browser redirect. Other failures reject.
  async function start(): Promise<boolean> {
    reset();
    status.value = 'starting';
    let res: DeviceStartResponse;
    try {
      res = await call('POST /api/auth/device/start');
    } catch (e) {
      reset();
      if (e instanceof ApiError && e.code === 'sign_in_code_unavailable') return false;
      throw e;
    }
    userCode.value = res.user_code;
    verificationUri.value = res.verification_uri;
    verificationUriComplete.value = res.verification_uri_complete || res.verification_uri;
    status.value = 'pending';
    poller = window.setInterval(() => void poll(), pollIntervalMs);
    return true;
  }

  // poll checks the in-flight flow once. Exposed so tests can step the flow
  // deterministically without the timer; the interval calls it in production.
  async function poll(): Promise<void> {
    let res: DevicePollResponse;
    try {
      res = await call('GET /api/auth/device/poll');
    } catch {
      // Transient error — keep polling, it may recover.
      return;
    }
    switch (res.status) {
      case 'done':
        stopPolling();
        status.value = 'done';
        break;
      case 'denied':
      case 'expired':
      case 'failed':
        fail(fromServer(res.error ?? ''));
        break;
      case 'idle':
        // The flow vanished server-side (e.g. a competing start cancelled it).
        fail('');
        break;
      // 'pending' — keep waiting.
    }
  }

  // cancel aborts an in-flight flow and clears state.
  async function cancel(): Promise<void> {
    stopPolling();
    try {
      await call('POST /api/auth/device/cancel');
    } catch {
      // Best effort — the flow expires server-side regardless.
    }
    reset();
  }

  // failRedirectUnavailable ends in the error state with the reason that the
  // browser /login redirect cannot complete on this instance. It stands in for
  // that redirect wherever the server reports it off (auth_redirect_enabled
  // false in /api/config), so the modal explains instead of the browser
  // leaving for a sign-in that would not come back.
  function failRedirectUnavailable() {
    fail(t('Sign-in cannot return to this page, because Wallfacer is not running on its usual port. Run “wallfacer auth login” in a terminal, or restart Wallfacer on that port.'));
  }

  // Any other failure than a missing code is said here, on the page they are on.
  async function loginOrFallback(fallback: () => void): Promise<void> {
    try {
      if (!(await start())) fallback();
    } catch (e) {
      fail(e instanceof ApiError ? e.message : '');
    }
  }

  return {
    status,
    userCode,
    verificationUri,
    verificationUriComplete,
    error,
    start,
    poll,
    cancel,
    reset,
    failRedirectUnavailable,
    loginOrFallback,
  };
}
