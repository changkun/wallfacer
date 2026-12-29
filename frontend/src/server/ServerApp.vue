<script setup lang="ts">
// The frame of the console on a server: a bar with the organization on screen and the menu
// of the person, and the page. Whoever is not signed in goes to the sign-in and comes back from
// there to the page they asked for.
import { computed, ref, watch } from 'vue';
import { useHead } from '@unhead/vue';
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router';
import BrandMark from '../ui/BrandMark.vue';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import EnlargedDiagram from '../ui/diagram/EnlargedDiagram.vue';
import LoadState from '../ui/LoadState.vue';
import OfflineBar from '../ui/OfflineBar.vue';
import PageBar from '../ui/PageBar.vue';
import Toaster from '../ui/Toaster.vue';
import { useConnection } from '../lib/connection';
import { connState } from '../lib/live';
import { usePrefsStore } from '../stores/prefs';
import PersonMenu from './PersonMenu.vue';
import { useProfileStore } from './profile';

const route = useRoute();
const router = useRouter();
const profile = useProfileStore();
const organization = computed(() => profile.me?.organizations?.find((o) => o.slug === route.params.org)?.name);
usePrefsStore(); // puts the theme on the page

useHead(computed(() => ({ title: [route.meta.title, 'Wallfacer'].filter(Boolean).join(' · ') })));

// Most pages here follow nothing and need no connection.
const connection = useConnection();
watch(connState, (is) => connection.now(is === 'closed' ? 'ok' : is));

// Another page begins at its top.
const pane = ref<HTMLElement | null>(null);
watch(() => [route.path, route.query.tab], () => { if (pane.value) pane.value.scrollTop = 0; }, { flush: 'post' });

watch(() => profile.signedOut && !route.meta.signedOut, (away) => {
  if (away) void router.replace({ path: '/signin', query: { return: route.fullPath } });
}, { immediate: true });
</script>

<template>
  <div ref="pane" class="server">
    <PageBar v-if="profile.me" class="server-bar" :name="organization ?? 'Wallfacer'" :to="organization ? undefined : '/'">
      <template #before><RouterLink to="/" class="server-mark reach" aria-label="Wallfacer"><BrandMark in-link :size="20" /></RouterLink></template>
      <PersonMenu />
    </PageBar>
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
/* The window itself does not scroll, see base.css. */
.server {
  display: flex;
  flex-direction: column;
  height: 100dvh;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  background: var(--bg);
  color: var(--ink);
  font-family: var(--font-sans);
  font-size: var(--fs-base);
}
.server-bar {
  position: sticky;
  top: 0;
  border-radius: 0;
}
.server-mark {
  display: flex;
}
/* The name of the page is not there, and the ground of an open tab would touch the mark. */
.topbar--tight .server-mark {
  margin-right: 6px;
}
.server-wait {
  width: min(480px, 100%);
  box-sizing: border-box;
  margin: 0 auto;
  padding: 40px 20px;
}
</style>
