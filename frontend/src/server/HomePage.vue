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
  <NarrowPage v-if="!profile.me?.open" title="You are in no organization">
    <p>Create one, or ask somebody for a link to theirs.</p>
    <button type="button" class="btn" @click="newOrganization">New organization…</button>
  </NarrowPage>
</template>
