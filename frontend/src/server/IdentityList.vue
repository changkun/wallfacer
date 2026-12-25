<script setup lang="ts">
// The ways in which a person signs in. Each new one leads to its service and
// back to this page, which says in ?failed= when it was not added.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { api } from '../api/client';
import type { SignInAddress, SignInIdentity, SignInService } from '../api/types';
import { labelOf, SIGN_IN_FAILURE } from '../lib/labels';
import SettingsCard from '../ui/SettingsCard.vue';
import AppMenu from '../ui/AppMenu.vue';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { useResource } from '../ui/resource';
import { useProfileStore } from './profile';

const profile = useProfileStore();
const dialog = useDialogStore();
const route = useRoute();
const loaded = useResource(async (signal) => {
  const [identities, services] = await Promise.all([
    profile.ask<SignInIdentity[]>('GET', '/api/me/identities', undefined, signal),
    api<SignInService[]>('GET', '/api/signin', undefined, signal),
  ]);
  return { identities, services };
});
const problem = computed(() => labelOf(SIGN_IN_FAILURE, route.query.failed?.toString(), SIGN_IN_FAILURE.failed));
const services = computed(() => (loaded.data.value?.services ?? []).map((s) => ({ id: s.id, label: s.name })));

const adding = useAction(async (service: string) => {
  window.location.href = (await profile.ask<SignInAddress>('POST', '/api/me/identities', { service, return: '/account' })).address;
}, { failed: 'Nothing was added.' });
const removing = useAction(async (i: SignInIdentity) => {
  await profile.ask('DELETE', `/api/me/identities/${i.id}`);
  await loaded.reload();
}, { failed: 'It was not removed.', key: (i) => i.id });

async function remove(i: SignInIdentity) {
  const sure = await dialog.confirm({
    title: `Remove ${i.service}?`, message: 'You can no longer sign in here with this account.', confirmLabel: 'Remove', danger: true,
  });
  if (sure) await removing.run(i);
}
</script>

<template>
  <SettingsCard title="Ways to sign in">
    <template #state>
      <AppMenu :items="services" label="Add a way to sign in" button-class="btn quiet" :disabled="!services.length || adding.busy()" @select="adding.run($event)">
        <AppIcon name="add" :size="12" />Add
      </AppMenu>
    </template>
    <p v-if="problem" role="alert" class="row problem">{{ problem }}</p>
    <LoadState v-slot="{ value }" :of="loaded" failed="The ways to sign in could not be loaded.">
      <div v-for="i in value.identities" :key="i.id" class="row">
        <div class="row-main">
          <span class="row-title">{{ i.service }}</span>
          <span class="row-help">{{ i.email || i.name }}</span>
        </div>
        <button v-if="value.identities.length > 1" type="button" class="btn quiet danger" :disabled="removing.busy(i.id)" @click="remove(i)">Remove</button>
      </div>
    </LoadState>
  </SettingsCard>
</template>

<style scoped>
.problem {
  margin: 0;
  background: var(--tint-red);
}
</style>
