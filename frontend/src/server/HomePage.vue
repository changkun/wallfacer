<script setup lang="ts">
// Leads to the organization that was open last.
import { watch } from 'vue';
import { useRouter } from 'vue-router';
import NarrowPage from './NarrowPage.vue';
import { useNewOrganization } from './newOrganization';
import { useProfileStore } from './profile';

const profile = useProfileStore();
const router = useRouter();
const newOrganization = useNewOrganization();
watch(() => profile.me?.open, (slug) => { if (slug) void router.replace(`/o/${slug}`); }, { immediate: true });
</script>

<template>
  <NarrowPage v-if="!profile.me?.open" title="No organization yet">
    <p>Create one, or ask a teammate for an invitation link.</p>
    <button type="button" class="btn lg" aria-label="New organization" @click="newOrganization">New</button>
  </NarrowPage>
</template>
