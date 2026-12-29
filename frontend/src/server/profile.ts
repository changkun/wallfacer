// Who is signed in to this server and where they belong. The session is a cookie
// that no script can read, so the server is asked.
import { defineStore } from 'pinia';
import { computed, markRaw } from 'vue';
import { ApiError } from '../api/client';
import type { Profile } from '../api/types';
import { call, type AnswerOf, type Asked, type Route } from '../stores/call';
import { useResource } from '../ui/resource';

export const useProfileStore = defineStore('profile', () => {
  /** Null when nobody is signed in. */
  const loaded = useResource<Profile | null>(async (signal) => {
    try {
      return await call('GET /api/me/profile', { signal });
    } catch (e) {
      if (signedOutBy(e)) return null;
      throw e;
    }
  });
  const me = computed(() => loaded.data.value ?? null);
  const signedOut = computed(() => loaded.data.value === null);

  /** call() for what needs a person. When the session has ended, nobody is signed in any more. */
  async function ask<R extends Route>(route: R, ...given: Asked<R>): Promise<AnswerOf<R>> {
    try {
      return await call(route, ...given);
    } catch (e) {
      if (signedOutBy(e)) loaded.data.value = null;
      throw e;
    }
  }

  async function signOut() {
    await call('POST /api/signout');
    loaded.data.value = null;
  }

  return { loaded: markRaw(loaded), me, signedOut, ask, signOut };
});

const signedOutBy = (e: unknown) => e instanceof ApiError && e.status === 401;
