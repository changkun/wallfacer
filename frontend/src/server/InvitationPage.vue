<script setup lang="ts">
import { useRoute, useRouter } from 'vue-router';
import { t } from '../i18n';
import LoadState from '../ui/LoadState.vue';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';
import NarrowPage from './NarrowPage.vue';
import { useProfileStore } from './profile';

const profile = useProfileStore();
const route = useRoute();
const router = useRouter();
const secret = String(route.params.secret);

const invitation = useResource((signal) => profile.ask('GET /api/invitations/{secret}', { secret, signal }));
const joining = useAction(async () => {
  const { organization } = await profile.ask('POST /api/invitations/{secret}', { secret });
  await profile.loaded.reload();
  await router.replace(`/o/${organization}`);
}, { failed: t('You could not join.') });
</script>

<template>
  <NarrowPage title="Invitation">
    <LoadState v-slot="{ value }" :of="invitation" :lines="2" failed="The invitation could not be opened.">
      <p>
        {{ value.by }} invited you to <strong>{{ value.organization }}</strong>.
        {{ profile.me?.email ? t('Members can see your name and your email address.') : t('Members can see your name.') }}
      </p>
      <button type="button" class="btn lg" :disabled="joining.busy()" @click="joining.run()">Join as {{ profile.me?.name }}</button>
    </LoadState>
  </NarrowPage>
</template>
