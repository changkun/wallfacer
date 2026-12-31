import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Refusal, serve, stores } from '../../tests/page';
import { useDeviceSignIn } from './useDeviceSignIn';

const CODE = {
  user_code: 'ABCD-1234',
  verification_uri: 'https://auth.latere.ai/device',
  verification_uri_complete: 'https://auth.latere.ai/device?user_code=ABCD-1234',
};
const START = 'POST /api/auth/device/start';
const POLL = 'GET /api/auth/device/poll';
const NO_CODE = new Refusal(409, 'no code here', 'sign_in_code_unavailable');

beforeEach(() => {
  stores();
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe('useDeviceSignIn', () => {
  it('starts the flow and exposes the code + verification url', async () => {
    serve({ [START]: CODE });
    const d = useDeviceSignIn();

    const started = await d.start();

    expect(started).toBe(true);
    expect(d.status.value).toBe('pending');
    expect(d.userCode.value).toBe('ABCD-1234');
    expect(d.verificationUriComplete.value).toContain('user_code=ABCD-1234');
    d.reset();
  });

  it('reports not-started without a code so the caller can fall back', async () => {
    serve({ [START]: NO_CODE });
    const d = useDeviceSignIn();

    const started = await d.start();

    expect(started).toBe(false);
    expect(d.status.value).toBe('idle');
  });

  it('loginOrFallback invokes the fallback when device sign-in is unavailable', async () => {
    serve({ [START]: NO_CODE });
    const d = useDeviceSignIn();
    const fallback = vi.fn();

    await d.loginOrFallback(fallback);

    expect(fallback).toHaveBeenCalledTimes(1);
    expect(d.status.value).toBe('idle');
  });

  it('loginOrFallback does not fall back when the device flow starts', async () => {
    serve({ [START]: CODE });
    const d = useDeviceSignIn();
    const fallback = vi.fn();

    await d.loginOrFallback(fallback);

    expect(fallback).not.toHaveBeenCalled();
    expect(d.status.value).toBe('pending');
    d.reset();
  });

  it('stays on the page and says so when latere.ai cannot be reached', async () => {
    serve({ [START]: new Refusal(502, 'The sign-in service did not return a code.') });
    const d = useDeviceSignIn();
    const fallback = vi.fn();

    await d.loginOrFallback(fallback);

    expect(fallback).not.toHaveBeenCalled();
    expect([d.status.value, d.error.value]).toEqual(['error', 'The sign-in service did not return a code.']);
  });

  it('failRedirectUnavailable as the fallback ends in the error state with its reason', async () => {
    serve({ [START]: NO_CODE });
    const d = useDeviceSignIn();

    await d.loginOrFallback(d.failRedirectUnavailable);

    expect(d.status.value).toBe('error');
    expect(d.error.value).toContain('cannot return to this page');
  });

  it('failRedirectUnavailable stops an in-flight flow from polling', async () => {
    serve({ [START]: CODE });
    const d = useDeviceSignIn();
    await d.start();
    const server = serve({ [POLL]: { status: 'pending' } });

    d.failRedirectUnavailable();
    await vi.advanceTimersByTimeAsync(10_000);

    expect(server.calls).toEqual([]);
    expect(d.status.value).toBe('error');
  });

  it('transitions to done when the poll completes', async () => {
    serve({ [START]: CODE });
    const d = useDeviceSignIn();
    await d.start();

    serve({ [POLL]: { status: 'done' } });
    await d.poll();

    expect(d.status.value).toBe('done');
  });

  it('surfaces a denied poll as a terminal error', async () => {
    serve({ [START]: CODE });
    const d = useDeviceSignIn();
    await d.start();

    serve({ [POLL]: { status: 'denied', error: 'Sign-in was denied.' } });
    await d.poll();

    expect(d.status.value).toBe('error');
    expect(d.error.value).toBe('Sign-in was denied.');
  });

  it('cancel posts to the cancel endpoint and resets', async () => {
    serve({ [START]: CODE });
    const d = useDeviceSignIn();
    await d.start();

    const server = serve({ 'POST /api/auth/device/cancel': null });
    await d.cancel();

    expect(server.sent('POST /api/auth/device/cancel')).toHaveLength(1);
    expect(d.status.value).toBe('idle');
  });
});
