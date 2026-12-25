<script setup lang="ts">
// The account at the foot of the rail: the menu every latere.ai product has,
// fed from this console's session. It offers the theme and not the language:
// the console's text is not translated.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { storeToRefs } from 'pinia';
import { AccountMenu, type AccountMenuItem, type AccountMenuLabelOverrides, type Principal } from 'latere-ui';

import { useAuthStore } from '../stores/auth';
import { accountRole } from './accountRole';
import { usePrefsStore } from '../stores/prefs';
import { useSignIn } from './useSignIn';
import DeviceSignInModal from './DeviceSignInModal.vue';

withDefaults(
  defineProps<{
    placement?: 'top-end' | 'bottom-start';
    /** App-specific rows (e.g. Me / Admin) rendered inside the menu. */
    extraItems?: AccountMenuItem[];
    /** The words of the menu, where the page around it is not in English. */
    labels?: AccountMenuLabelOverrides;
    themeWords?: { theme: string; light: string; dark: string; auto: string };
  }>(),
  {
    placement: 'bottom-start',
    extraItems: () => [],
    labels: () => ({ signIn: 'Sign in via latere.ai' }),
    themeWords: () => ({ theme: 'Theme', light: 'Light', dark: 'Dark', auto: 'System' }),
  },
);

const auth = useAuthStore();

// Users of an organization stay without a role: /api/me does not say which one
// they have there, and the menu must not guess.
const principal = computed<Principal | null>(() => {
  const m = auth.me;
  if (!m) return null;
  const role = accountRole(m);
  return { ...m, role };
});
const prefs = usePrefsStore();
const router = useRouter();
const { theme } = storeToRefs(prefs);
const switching = ref<string | null>(null);

const signIn = useSignIn();
const { modalOpen: signInModalOpen, modalProps: signInModalProps } = signIn;

const THEMES = ['light', 'dark', 'auto'] as const;

function onSwitch(id: string) {
  // An org switch completes through /login, so it is not started where that
  // redirect is off; the session and its org stay as they are.
  if (!signIn.redirectEnabled.value) {
    signIn.failRedirectUnavailable();
    return;
  }
  switching.value = id;
  void auth.switchOrg(id);
}
</script>

<template>
  <AccountMenu
    :principal="principal"
    :placement="placement"
    :extra-items="extraItems"
    :labels="labels"
    :switching-org-id="switching"
    @switch-org="onSwitch"
    @logout="auth.logout()"
    @login="signIn.start()"
    @navigate="(p: string) => router.push(p)"
  >
    <template #prefs>
      <div class="account-theme">
        <span>{{ themeWords.theme }}</span>
        <div class="seg compact" role="group" :aria-label="themeWords.theme">
          <button
            v-for="o in THEMES" :key="o" type="button" class="seg-btn" :class="{ on: theme === o }"
            :aria-pressed="theme === o" @click="prefs.setTheme(o)"
          >{{ themeWords[o] }}</button>
        </div>
      </div>
    </template>
  </AccountMenu>

  <DeviceSignInModal
    v-if="signInModalOpen"
    v-bind="signInModalProps"
    @cancel="signIn.cancel()"
    @retry="signIn.start()"
  />
</template>

<style scoped>
.account-theme {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding: 6px 6px 6px 12px;
  font-size: var(--fs-base);
}
/* The menu is as wide as the rail, which leaves little beside the word. */
.account-theme .seg {
  gap: 0;
  padding: 2px;
}
.account-theme .seg-btn {
  padding: 0 6px;
}
</style>
