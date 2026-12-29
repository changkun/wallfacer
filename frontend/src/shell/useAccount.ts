// What the frame of the console finds out by itself about who is signed in and which version runs.
import { computed, watch } from 'vue';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useWhileSeen } from '../ui/whileSeen';

const HOUR_MS = 3_600_000;

/** Asks who is signed in as soon as a sign-in is offered, and again and again for a newer version, which the server can find while the page is open. */
export function useAccount() {
  const auth = useAuthStore();
  const config = useConfigStore();
  const offered = computed(() => config.server?.auth_enabled === true);
  watch(offered, (on) => { if (on && !auth.loaded) void auth.fetchMe(); }, { immediate: true });
  useWhileSeen(config.load, HOUR_MS);
}
