<script setup lang="ts">
// The ways in which a person signs in. Each new one leads to its service and
// back to this page, which says in ?failed= when it was not added.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import type { SignInIdentity } from '../api/types';
import { t } from '../i18n';
import { labelOf, SIGN_IN_FAILURE } from '../lib/labels';
import { call } from '../stores/call';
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
    profile.ask('GET /api/me/identities', { signal }),
    call('GET /api/signin', { signal }),
  ]);
  return { identities, services };
});
const problem = computed(() => labelOf(SIGN_IN_FAILURE, route.query.failed?.toString(), SIGN_IN_FAILURE.failed));
const services = computed(() => (loaded.data.value?.services ?? []).map((s) => ({ id: s.id, label: s.name })));

const adding = useAction(async (service: string) => {
  window.location.href = (await profile.ask('POST /api/me/identities', { body: { service, return: '/account' } })).address;
}, { failed: t('The account was not added.') });
const removing = useAction(async (i: SignInIdentity) => {
  await profile.ask('DELETE /api/me/identities/{id}', { id: i.id });
  await loaded.reload();
}, { failed: t('The account was not removed.'), key: (i) => i.id });

async function remove(i: SignInIdentity) {
  const sure = await dialog.confirm({
    title: t('Remove {0}?', i.service), message: t('You can no longer sign in here with this account.'), confirmLabel: t('Remove'), danger: true,
  });
  if (sure) await removing.run(i);
}
</script>

<template>
  <SettingsCard title="Sign-in">
    <template #state>
      <AppMenu :items="services" label="Add sign-in method" button-class="btn quiet" :disabled="!services.length || adding.busy()" @select="adding.run($event)">
        <AppIcon name="add" :size="12" />Add
      </AppMenu>
    </template>
    <p v-if="problem" role="alert" class="row problem">{{ problem }}</p>
    <LoadState v-slot="{ value }" :of="loaded" failed="The sign-in methods could not be loaded.">
      <div v-for="i in value.identities" :key="i.id" class="row">
        <div class="row-main in-line">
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
