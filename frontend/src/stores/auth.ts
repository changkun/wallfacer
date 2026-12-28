// Who is signed in, and the ways in and out. The server keeps the session in a
// cookie. A sign-out, a sign-in by redirect and a change of the organization by
// redirect leave the console for another address, which leads back to a console
// that starts anew.
import { defineStore } from 'pinia';
import { ref } from 'vue';
import { api, ApiError } from '../api/client';
import type { Account, SessionChange } from '../api/types';

export const useAuthStore = defineStore('auth', () => {
  /** Null while nobody is signed in, or nobody was asked for yet. */
  const me = ref<Account | null>(null);
  /** Whether the server was asked, also when it gave no answer. */
  const loaded = ref(false);

  async function fetchMe(): Promise<void> {
    try {
      // The answer is empty without a session.
      me.value = await api<Account | null>('GET', '/api/me');
    } catch (e) {
      // Any other failure says nothing about the session, and the banner over
      // the page says that the server does not answer.
      if (e instanceof ApiError && e.status === 401) me.value = null;
    } finally {
      loaded.value = true;
    }
  }

  function login(): void {
    window.location.href = '/login?return_to=%2F';
  }

  /** Signs out here and, on the page that it leads to, at latere.ai. */
  async function logout(): Promise<void> {
    window.location.href = (await api<SessionChange>('POST', '/logout')).redirect;
  }

  /**
   * Goes over to an organization, or to the personal account with an empty id.
   * It fails when the server refuses, and the session stays as it is.
   */
  async function switchOrg(id: string): Promise<void> {
    window.location.href = await signInTo(id);
  }

  /** The address that signs in to an organization. */
  async function signInTo(id: string): Promise<string> {
    try {
      return (await api<SessionChange>('POST', '/api/me/switch-org', { org_id: id })).redirect;
    } catch (e) {
      // Without a session there is none to end first.
      if (e instanceof ApiError && e.status === 401) return `/login?org_id=${encodeURIComponent(id)}`;
      throw e;
    }
  }

  return { me, loaded, fetchMe, login, logout, switchOrg };
});
