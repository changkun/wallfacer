// Who is signed in to this server and where they belong. The session is a cookie
// that no script can read, so the server is asked.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import { api, ApiError } from '../api/client';
import type { Profile, Full } from '../api/types';
import { useResource } from '../ui/resource';

export const useProfileStore = defineStore('profile', () => {
  /** Null when nobody is signed in. */
  const loaded = useResource<Full<Profile> | null>(async (signal) => {
    try {
      return await api<Full<Profile>>('GET', '/api/me', undefined, signal);
    } catch (e) {
      if (signedOutBy(e)) return null;
      throw e;
    }
  });
  const me = computed(() => loaded.data.value ?? null);
  const signedOut = computed(() => loaded.data.value === null);

  /** api() for what needs a person. When the session has ended, nobody is signed in any more. */
  async function ask<T = unknown>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
    try {
      return await api<T>(method, path, body, signal);
    } catch (e) {
      if (signedOutBy(e)) loaded.data.value = null;
      throw e;
    }
  }

  async function signOut() {
    await api('POST', '/api/signout');
    loaded.data.value = null;
  }

  return { loaded: markRaw(loaded), me, signedOut, ask, signOut };
});

const signedOutBy = (e: unknown) => e instanceof ApiError && e.status === 401;
