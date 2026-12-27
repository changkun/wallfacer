<script setup lang="ts">
import { useRoute, useRouter } from 'vue-router';
import type { Invitation, OrganizationChoice } from '../api/types';
import LoadState from '../ui/LoadState.vue';
import { useAction } from '../ui/action';
import { useResource } from '../ui/resource';
import NarrowPage from './NarrowPage.vue';
import { useProfileStore } from './profile';

const profile = useProfileStore();
const route = useRoute();
const router = useRouter();
const address = `/api/invitations/${encodeURIComponent(String(route.params.secret))}`;

const invitation = useResource((signal) => profile.ask<Invitation>('GET', address, undefined, signal));
const joining = useAction(async () => {
  const { organization } = await profile.ask<OrganizationChoice>('POST', address);
  await profile.loaded.reload();
  await router.replace(`/o/${organization}`);
}, { failed: 'You did not join.' });
</script>

<template>
  <NarrowPage title="Invitation">
    <LoadState v-slot="{ value }" :of="invitation" :lines="2" failed="The invitation cannot be opened.">
      <p>
        {{ value.by }} invites you to the organization <strong>{{ value.organization }}</strong>.
        Its members will see your {{ profile.me?.email ? 'name and your email address' : 'name' }}.
      </p>
      <button type="button" class="btn lg" :disabled="joining.busy()" @click="joining.run()">Join as {{ profile.me?.name }}</button>
    </LoadState>
  </NarrowPage>
</template>
