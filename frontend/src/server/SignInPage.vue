<script setup lang="ts">
// The ways to sign in to this server. Each leads to a service and from there
// back to the page that was asked for.
import { computed, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { SignInService } from '../api/types';
import { t } from '../i18n';
import { labelOf, SIGN_IN_FAILURE } from '../lib/labels';
import { call } from '../stores/call';
import AppIcon from '../ui/AppIcon.vue';
import BrandMark from '../ui/BrandMark.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import NarrowPage from './NarrowPage.vue';
import { useProfileStore } from './profile';
import { returnTo } from './returnTo';
import { serviceIcon } from './serviceIcon';

const route = useRoute();
const router = useRouter();
const profile = useProfileStore();
const services = useResource((signal) => call('GET /api/signin', { signal }));

const back = computed(() => returnTo(route.query));
const address = (service: SignInService) => `/signin/${service.id}?return=${encodeURIComponent(back.value)}`;
const problem = computed(() => labelOf(SIGN_IN_FAILURE, route.query.failed?.toString(), SIGN_IN_FAILURE.failed));
const why = computed(() => {
  if (back.value.startsWith('/invite/')) return t('Sign in to open the invitation.');
  if (back.value.startsWith('/connect')) return t('Sign in to connect the computer.');
  return '';
});

watch(() => profile.me, (me) => { if (me) void router.replace(back.value); }, { immediate: true });
</script>

<template>
  <NarrowPage title="Sign in to Wallfacer">
    <template #top><BrandMark :size="44" /></template>
    <p v-if="problem" role="alert" class="signin-problem">{{ problem }}</p>
    <p v-if="why">{{ why }}</p>
    <LoadState :of="services" :lines="2" failed="The sign-in methods could not be loaded." :is-empty="(list) => !list.length">
      <template #default="{ value }">
        <a v-for="s in value" :key="s.id" class="btn ghost lg block" :href="address(s)">
          <AppIcon v-if="serviceIcon(s.id)" :name="serviceIcon(s.id)!" />Continue with {{ s.name }}
        </a>
      </template>
      <template #empty><p>No sign-in method is set up. Add one on the server with <code>WALLFACER_SIGNIN</code>.</p></template>
    </LoadState>
  </NarrowPage>
</template>

<style scoped>
.signin-problem {
  padding: 8px 12px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
}
</style>
