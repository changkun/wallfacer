// The sign-in with a code (RFC 8628): asks the server for one, then for the
// answer until the person has confirmed it on latere.ai. useSignIn adds what
// happens after it and where there is no such sign-in.
import { ref } from 'vue';

import { api, ApiError } from '../api/client';
import type { DevicePollResponse, DeviceSignInRequest, DeviceStartResponse } from '../api/types';

// idle: nothing in flight. starting: /start in flight. pending: waiting for the
// user to approve. done: signed in. error: denied/expired/failed.
export type DeviceSignInStatus = 'idle' | 'starting' | 'pending' | 'done' | 'error';

/** Why the sign-in ended without an account. */
export type DeviceSignInError = 'denied' | 'expired' | 'failed' | 'unreachable' | 'redirect_unavailable';

// pollIntervalMs is the cadence for the local /poll endpoint (cheap, same
// origin); the backend owns the slower upstream device-token polling.
const pollIntervalMs = 2000;

export function useDeviceSignIn() {
  const status = ref<DeviceSignInStatus>('idle');
  const userCode = ref('');
  const verificationUri = ref('');
  const verificationUriComplete = ref('');
  const error = ref<DeviceSignInError | ''>('');

  let poller: number | undefined;

  function stopPolling() {
    if (poller !== undefined) {
      window.clearInterval(poller);
      poller = undefined;
    }
  }

  function reset() {
    stopPolling();
    status.value = 'idle';
    userCode.value = '';
    verificationUri.value = '';
    verificationUriComplete.value = '';
    error.value = '';
  }

  // start begins the device flow, for an organization, or for the personal
  // account with an empty id. Without one latere.ai decides. Returns true when
  // the local flow started (the caller shows the modal) and false when device
  // sign-in is unavailable (503), signaling the caller to fall back to the
  // browser redirect. Other failures reject.
  async function start(organization?: string): Promise<boolean> {
    reset();
    status.value = 'starting';
    let res: DeviceStartResponse;
    try {
      const forWhom: DeviceSignInRequest = organization ? { org_id: organization } : { personal: organization === '' };
      res = await api<DeviceStartResponse>('POST', '/api/auth/device/start', forWhom);
    } catch (e) {
      reset();
      if (e instanceof ApiError && e.status === 503) return false;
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
      res = await api<DevicePollResponse>('GET', '/api/auth/device/poll');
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
        stopPolling();
        error.value = res.status;
        status.value = 'error';
        break;
      case 'failed':
        // Server-side failure (e.g. the token store could not persist the
        // token). Distinct from user denial; surface it as a generic failure.
        stopPolling();
        error.value = 'failed';
        status.value = 'error';
        break;
      case 'idle':
        // The flow vanished server-side (e.g. a competing start cancelled it).
        stopPolling();
        error.value = 'failed';
        status.value = 'error';
        break;
      // 'pending' — keep waiting.
    }
  }

  // cancel aborts an in-flight flow and clears state.
  async function cancel(): Promise<void> {
    stopPolling();
    try {
      await api('POST', '/api/auth/device/cancel');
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
    stopPolling();
    error.value = 'redirect_unavailable';
    status.value = 'error';
  }

  // Only a server without this kind of sign-in sends the person elsewhere. Any
  // other failure is said here, on the page they are on.
  async function loginOrFallback(fallback: () => void): Promise<void> {
    try {
      if (!(await start())) fallback();
    } catch {
      error.value = 'unreachable';
      status.value = 'error';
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
