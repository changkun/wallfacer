<script setup lang="ts">
import { ref, computed, onMounted } from 'vue';
import type { AccountMenuItem } from 'latere-ui';
import { useAuthStore } from '../stores/auth';
import BrandMark from '../ui/BrandMark.vue';
import { REPOSITORY_URL } from './platform';
import AccountControl from '../shell/AccountControl.vue';
import { useT } from '../i18n';

const auth = useAuthStore();
const t = useT();

const mobileNavOpen = ref(false);

// Me / Admin live on the auth service; surface them as external rows inside the
// shared AccountMenu so the landing nav matches the platform chrome.
const accountExtras = computed<AccountMenuItem[]>(() => {
  const url = auth.me?.auth_url;
  if (!url) return [];
  return [
    { label: t.value('nav.me'), href: `${url}/me` },
    { label: t.value('nav.admin'), href: `${url}/admin` },
  ];
});

const words = <K extends string>(at: string, keys: readonly K[]) =>
  Object.fromEntries(keys.map((k) => [k, t.value(`${at}.${k}`)])) as Record<K, string>;
const accountWords = computed(() => words('nav.account', ['signIn', 'signOut', 'notSignedIn', 'account', 'organizations', 'personal', 'noOrganization', 'owner']));
const themeWords = computed(() => words('nav.theme', ['theme', 'light', 'dark', 'auto']));

onMounted(() => {
  if (!auth.loaded) auth.fetchMe();
});
</script>

<template>
  <header class="site-header">
    <nav class="nav-container">
      <!-- Logo -->
      <router-link to="/" class="logo-link">
        <BrandMark class="logo-icon" :size="20" />
        <span class="logo-text wallfacer-brand">Wallfacer</span>
      </router-link>

      <!-- Nav links -->
      <div class="nav-links" :class="{ 'open': mobileNavOpen }">
        <router-link to="/" class="nav-link">{{ t('nav.home') }}</router-link>
        <router-link to="/install" class="nav-link">{{ t('nav.download') }}</router-link>
        <a :href="REPOSITORY_URL" class="nav-link nav-icon-link" target="_blank" rel="noopener" title="GitHub" aria-label="GitHub"><svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor"><path d="M12 0C5.37 0 0 5.37 0 12c0 5.31 3.435 9.795 8.205 11.385.6.105.825-.255.825-.57 0-.285-.015-1.23-.015-2.235-3.015.555-3.795-.735-4.035-1.41-.135-.345-.72-1.41-1.23-1.695-.42-.225-1.02-.78-.015-.795.945-.015 1.62.87 1.845 1.23 1.08 1.815 2.805 1.305 3.495.99.105-.78.42-1.305.765-1.605-2.67-.3-5.46-1.335-5.46-5.925 0-1.305.465-2.385 1.23-3.225-.12-.3-.54-1.53.12-3.18 0 0 1.005-.315 3.3 1.23.96-.27 1.98-.405 3-.405s2.04.135 3 .405c2.295-1.56 3.3-1.23 3.3-1.23.66 1.65.24 2.88.12 3.18.765.84 1.23 1.905 1.23 3.225 0 4.605-2.805 5.625-5.475 5.925.435.375.81 1.095.81 2.22 0 1.605-.015 2.895-.015 3.3 0 .315.225.69.825.57A12.02 12.02 0 0024 12c0-6.63-5.37-12-12-12z"/></svg></a>

        <!-- Shared latere-ui account menu: signed-in dropdown (org switcher,
             prefs, Me/Admin, sign out) and the signed-out sign-in CTA. -->
        <AccountControl v-if="auth.loaded" placement="top-end" :extra-items="accountExtras" :labels="accountWords" :theme-words="themeWords" />
      </div>

      <!-- Mobile toggle -->
      <button class="nav-mobile-toggle" type="button" :aria-expanded="mobileNavOpen" :aria-label="t('site.nav.menu')" @click="mobileNavOpen = !mobileNavOpen">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="3" y1="6" x2="21" y2="6"/><line x1="3" y1="12" x2="21" y2="12"/><line x1="3" y1="18" x2="21" y2="18"/></svg>
      </button>
    </nav>
  </header>
</template>
