// Signing in to a provider: the person agrees in another window, and this one
// asks the server until it has the answer.
import { onUnmounted, ref } from 'vue';
import { api } from '../api/client';
import { reason } from '../ui/action';

const ASK_MS = 2000;
const GIVE_UP_MS = 5 * 60_000;

export function useHarnessSignIn(provider: string, done: () => unknown) {
  const state = ref<'none' | 'starting' | 'waiting'>('none');
  /** Where the person signs in, to open it again. */
  const address = ref('');
  const error = ref('');
  let timer: ReturnType<typeof setTimeout> | undefined;

  function end(why = '') {
    clearTimeout(timer);
    state.value = 'none';
    error.value = why && `You are not signed in. ${why}`;
  }

  async function start() {
    if (state.value === 'starting') return;
    clearTimeout(timer);
    error.value = '';
    state.value = 'starting';
    try {
      const answer = await api<{ authorize_url?: string; error?: string }>('POST', `/api/auth/${provider}/start`);
      if (!answer.authorize_url) return end(answer.error || 'The provider gave no page to sign in on. Try again.');
      address.value = answer.authorize_url;
    } catch (e) {
      return end(reason(e));
    }
    state.value = 'waiting';
    window.open(address.value, '_blank', 'noopener');
    ask(Date.now() + GIVE_UP_MS);
  }

  function ask(until: number) {
    timer = setTimeout(async () => {
      const mine = timer;
      // No answer is not the end: the server may only be away for a moment.
      const answer = await api<{ state: string; error?: string }>('GET', `/api/auth/${provider}/status`).catch(() => null);
      if (mine !== timer || state.value !== 'waiting') return;
      if (answer?.state === 'success') {
        end();
        await done();
      } else if (answer?.state === 'error') {
        end(answer.error);
      } else if (Date.now() > until) {
        end('Nothing came back within 5 minutes. Try again.');
      } else {
        ask(until);
      }
    }, ASK_MS);
  }

  async function cancel() {
    end();
    // The page has stopped waiting either way.
    await api('POST', `/api/auth/${provider}/cancel`).catch(() => null);
  }

  onUnmounted(() => clearTimeout(timer));
  return { state, address, error, start, cancel };
}
