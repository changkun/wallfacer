// What the frame of the console finds out by itself about who is signed in and which version runs.
import { computed, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { t } from '../i18n';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useToastStore } from '../ui/toast';
import { useWhileSeen } from '../ui/whileSeen';

const HOUR_MS = 3_600_000;

const REASONS: Record<string, string> = {
  access_denied: t('Sign-in was denied.'),
  not_saved: t('The sign-in could not be saved on this computer.'),
};

/**
 * Asks who is signed in as soon as a sign-in is offered, and again when somebody comes back to the
 * page: a command in a terminal can have changed it. It asks for a newer version as well, which
 * the server can find while the page is open.
 */
export function useAccount() {
  const auth = useAuthStore();
  const config = useConfigStore();
  const offered = computed(() => config.server?.auth_enabled === true);
  watch(offered, (on) => { if (on && !auth.loaded) void auth.fetchMe(); }, { immediate: true });
  useWhileSeen(config.load, HOUR_MS);
  useWhileSeen(() => (offered.value ? auth.fetchMe() : undefined), HOUR_MS);

  // A sign-in on the page of the service that failed comes back with the reason in the address.
  const route = useRoute();
  const router = useRouter();
  const toasts = useToastStore();
  watch(() => route.query.auth_error, (why) => {
    if (!why) return;
    toasts.push(REASONS[String(why)] ?? t('Sign-in failed. Try again.'), { kind: 'error' });
    const { auth_error: _, ...query } = route.query;
    void router.replace({ query, hash: route.hash });
  }, { immediate: true });
}
