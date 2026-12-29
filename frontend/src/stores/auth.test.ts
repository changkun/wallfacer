import { beforeEach, describe, expect, it } from 'vitest';
import { Refusal, serve, stores, type Answer } from '../../tests/page';
import { useAuthStore } from './auth';

let auth: ReturnType<typeof useAuthStore>;
beforeEach(() => {
  stores();
  auth = useAuthStore();
});

describe('who is signed in', () => {
  const ada = { principal_id: 'u1', name: 'Ada Lovelace' };
  const asked = async (answer: Answer<'GET /api/me'>) => {
    serve({ 'GET /api/me': answer });
    await auth.fetchMe();
    return auth.me?.name;
  };

  it('is nobody without a session', async () => {
    expect(auth.loaded).toBe(false);
    expect(await asked(new Response(null, { status: 204 }))).toBeUndefined();
    expect(auth.loaded).toBe(true);
  });

  it('is nobody any more once the session has ended', async () => {
    expect(await asked(ada)).toBe('Ada Lovelace');
    expect(await asked(new Refusal(401, 'not signed in'))).toBeUndefined();
  });

  it('stays the same person while the server has trouble', async () => {
    expect(await asked(ada)).toBe('Ada Lovelace');
    expect(await asked(new Refusal(502, 'no answer'))).toBe('Ada Lovelace');
  });

  it('is asked for once, also without an answer', async () => {
    expect(await asked(new Refusal(502, 'no answer'))).toBeUndefined();
    expect(auth.loaded).toBe(true);
  });
});
