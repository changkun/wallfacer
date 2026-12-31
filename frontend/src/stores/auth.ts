// Who is signed in on this computer, and the ways in and out. The sign-in is of the
// computer, not of the browser: a command in a terminal can begin or end it too. A
// sign-out and a sign-in by redirect leave the console for another address, which leads
// back to a console that starts anew.
import { defineStore } from 'pinia';
import { ref } from 'vue';
import { ApiError } from '../api/client';
import type { Account } from '../api/types';
import { call } from './call';

export const useAuthStore = defineStore('auth', () => {
  /** Null while nobody is signed in, or nobody was asked for yet. */
  const me = ref<Account | null>(null);
  /** Whether the server was asked, also when it gave no answer. */
  const loaded = ref(false);

  async function fetchMe(): Promise<void> {
    try {
      // The answer is empty while nobody is signed in.
      me.value = await call('GET /api/me');
    } catch (e) {
      // Any other failure says nothing about the sign-in, and the banner over
      // the page says that the server does not answer.
      if (e instanceof ApiError && e.status === 401) me.value = null;
    } finally {
      loaded.value = true;
    }
  }

  function login(): void {
    window.location.href = '/login?return_to=%2F';
  }

  /** Signs this computer out and, on the page that it leads to, the browser at latere.ai. */
  async function logout(): Promise<void> {
    window.location.href = (await call('POST /logout')).redirect;
  }

  return { me, loaded, fetchMe, login, logout };
});
