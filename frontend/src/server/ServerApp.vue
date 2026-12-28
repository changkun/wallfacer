<script setup lang="ts">
// The frame of the console on a server: a bar with the menu of the person, and
// the page. Whoever is not signed in goes to the sign-in and comes back from
// there to the page they asked for.
import { computed, watch } from 'vue';
import { useHead } from '@unhead/vue';
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router';
import BrandMark from '../ui/BrandMark.vue';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import EnlargedDiagram from '../ui/diagram/EnlargedDiagram.vue';
import LoadState from '../ui/LoadState.vue';
import OfflineBar from '../ui/OfflineBar.vue';
import Toaster from '../ui/Toaster.vue';
import { useConnection } from '../lib/connection';
import { connState } from '../lib/live';
import { usePrefsStore } from '../stores/prefs';
import PersonMenu from './PersonMenu.vue';
import { useProfileStore } from './profile';

const route = useRoute();
const router = useRouter();
const profile = useProfileStore();
usePrefsStore(); // puts the theme on the page

useHead(computed(() => ({ title: [route.meta.title, 'Wallfacer'].filter(Boolean).join(' · ') })));

// Most pages here follow nothing and need no connection.
const connection = useConnection();
watch(connState, (is) => connection.now(is === 'closed' ? 'ok' : is));

watch(() => profile.signedOut && !route.meta.signedOut, (away) => {
  if (away) void router.replace({ path: '/signin', query: { return: route.fullPath } });
}, { immediate: true });
</script>

<template>
  <div class="server">
    <header v-if="profile.me" class="server-bar frost">
      <BrandMark :size="22" />
      <RouterLink to="/" class="server-name">Wallfacer</RouterLink>
      <div class="server-menu"><PersonMenu /></div>
    </header>
    <OfflineBar />
    <RouterView v-if="route.meta.signedOut" />
    <div v-else-if="!profile.me" class="server-wait">
      <LoadState :of="profile.loaded" failed="Your account could not be loaded." />
    </div>
    <RouterView v-else :key="route.path" />
    <EnlargedDiagram />
    <ConfirmDialog />
    <Toaster />
  </div>
</template>

<style scoped>
.server {
  display: flex;
  flex-direction: column;
  min-height: 100dvh;
  background: var(--bg);
  color: var(--ink);
  font-family: var(--font-sans);
  font-size: var(--fs-base);
}
.server-bar {
  position: sticky;
  top: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
  height: 44px;
  padding: 0 12px 0 14px;
  border-bottom: 1px solid var(--rule);
}
.server-name {
  color: var(--ink);
  font-weight: var(--fw-medium);
  text-decoration: none;
}
.server-menu {
  margin-left: auto;
}
.server-wait {
  width: min(480px, 100%);
  box-sizing: border-box;
  margin: 0 auto;
  padding: 40px 20px;
}
</style>
