// Who is signed in, and the ways in and out. The server keeps the session in a
// cookie, so a sign-in, a sign-out and a change of the organization leave the
// console for an address of the server, which leads back to a console that
// starts anew.
import { defineStore } from 'pinia';
import { ref } from 'vue';
import { api, ApiError } from '../api/client';
import type { Account, OrganizationSwitch } from '../api/types';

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

  function logout(): void {
    window.location.href = '/logout';
  }

  /** Goes over to an organization, or to the personal account with an empty id. */
  async function switchOrg(id: string): Promise<void> {
    let next: string;
    try {
      const { redirect } = await api<OrganizationSwitch>('POST', '/api/me/switch-org', { org_id: id });
      next = redirect || '/';
    } catch {
      // The sign-in for that organization gets there as well, or says why not.
      next = `/login?return_to=%2F&org_id=${encodeURIComponent(id)}`;
    }
    window.location.href = next;
  }

  return { me, loaded, fetchMe, login, logout, switchOrg };
});
