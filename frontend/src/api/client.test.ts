import { describe, it, expect, afterEach, vi } from 'vitest';
import { ApiError, authHeaders, readJSON, request, withAuthToken } from './client';

function setKey(key: string | undefined) {
  if (key === undefined) {
    (window as { __WALLFACER__?: unknown }).__WALLFACER__ = undefined;
  } else {
    (window as { __WALLFACER__?: { serverApiKey: string } }).__WALLFACER__ = { serverApiKey: key };
  }
}

describe('client auth helpers', () => {
  afterEach(() => setKey(undefined));

  it('authHeaders returns a Bearer header only when a key is present', () => {
    expect(authHeaders()).toEqual({});
    setKey('k2');
    expect(authHeaders()).toEqual({ Authorization: 'Bearer k2' });
  });

  it('withAuthToken appends token with the correct separator', () => {
    expect(withAuthToken('/api/x')).toBe('/api/x'); // no key → unchanged
    setKey('k3');
    expect(withAuthToken('/api/x')).toBe('/api/x?token=k3');
    // URL already has a query string → use & (e.g. terminal WS url).
    expect(withAuthToken('/api/x?a=1')).toBe('/api/x?a=1&token=k3');
  });

  it('withAuthToken url-encodes the key', () => {
    setKey('a/b c');
    expect(withAuthToken('/api/x')).toBe('/api/x?token=a%2Fb%20c');
  });
});

function mockFetch(status: number, statusText: string, body: string, contentType: string) {
  const res = {
    ok: status >= 200 && status < 300,
    status,
    statusText,
    headers: { get: () => contentType },
    text: () => Promise.resolve(body),
  };
  return vi.fn(() => Promise.resolve(res as unknown as Response));
}

describe('a request', () => {
  afterEach(() => vi.restoreAllMocks());

  it('surfaces a plain-text error body (http.Error) instead of the status text', async () => {
    vi.stubGlobal('fetch', mockFetch(409, 'Conflict',
      'specs/local/x.md: cancel the dispatched task before archiving', 'text/plain'));
    await expect(request('POST', '/api/o/local/w/one/specs/transition'))
      .rejects.toMatchObject({
        status: 409,
        message: 'specs/local/x.md: cancel the dispatched task before archiving',
      });
  });

  it('prefers a JSON message field', async () => {
    vi.stubGlobal('fetch', mockFetch(409, 'Conflict',
      JSON.stringify({ message: 'task is busy' }), 'application/json'));
    await expect(request('POST', '/api/x')).rejects.toMatchObject({ message: 'task is busy' });
  });

  it('surfaces the message and the code of an error envelope', async () => {
    const message = 'Sign-in by browser redirect is off because Wallfacer is not running on its configured port.';
    vi.stubGlobal('fetch', mockFetch(503, 'Service Unavailable', JSON.stringify({
      error: {
        code: 'redirect_sign_in_unavailable',
        message,
        details: { redirect_url: 'http://localhost:8080/callback', bound_port: 53211 },
      },
    }), 'application/json'));
    const err = await request('POST', '/api/me/switch-org').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 503, message, code: 'redirect_sign_in_unavailable' });
    // The developer detail stays on the parsed body.
    expect((err as ApiError).body).toMatchObject({ error: { details: { bound_port: 53211 } } });
  });

  it('keeps the code of an envelope that carries no message', async () => {
    vi.stubGlobal('fetch', mockFetch(503, 'Service Unavailable',
      JSON.stringify({ error: { code: 'redirect_sign_in_unavailable' } }), 'application/json'));
    await expect(request('GET', '/api/x')).rejects.toMatchObject({
      message: 'The server answered with an error (503).',
      code: 'redirect_sign_in_unavailable',
    });
  });

  it('leaves the code empty for the string error form and for plain text', async () => {
    vi.stubGlobal('fetch', mockFetch(409, 'Conflict',
      JSON.stringify({ error: 'thread locked' }), 'application/json'));
    await expect(request('POST', '/api/x')).rejects.toMatchObject({ message: 'thread locked', code: '' });

    vi.stubGlobal('fetch', mockFetch(503, 'Service Unavailable', 'auth not configured', 'text/plain'));
    await expect(request('GET', '/api/x')).rejects.toMatchObject({ message: 'auth not configured', code: '' });
  });

  it('says in words that no answer came', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    await expect(request('GET', '/api/x')).rejects.toMatchObject({ status: 0, code: 'unreachable', message: expect.stringContaining('does not answer') });
  });
  it('leaves a request that the caller took back alone', async () => {
    const aborted = new DOMException('aborted', 'AbortError');
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(aborted));
    await expect(request('GET', '/api/x', { signal: AbortSignal.abort() })).rejects.toBe(aborted);
  });
  it('says that the server failed when the body is empty', async () => {
    vi.stubGlobal('fetch', mockFetch(500, 'Internal Server Error', '', 'text/plain'));
    await expect(request('GET', '/api/x')).rejects.toMatchObject({ message: 'The server answered with an error (500).' });
  });

  it('gives an answer as it came, with its headers', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('{"a": 1.0}', { headers: { ETag: '"v1"' } })));
    const res = await request('GET', '/api/x', { headers: { 'If-Match': '"v0"' } });
    expect(await res.text()).toBe('{"a": 1.0}');
    expect(res.headers.get('ETag')).toBe('"v1"');
    expect(vi.mocked(fetch).mock.calls[0][1]!.headers).toEqual({ 'If-Match': '"v0"' });
  });

  it('reads what is JSON, and says so when it is not', async () => {
    expect(await readJSON(Response.json({ a: 1 }))).toEqual({ a: 1 });
    expect(await readJSON(new Response(null, { status: 204 }))).toBeNull();
    await expect(readJSON(new Response('<h1>Sign in to the network</h1>'))).rejects.toMatchObject({ code: 'unreadable', message: expect.stringContaining('cannot be read') });
  });
});
