<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import PageFrame from '../ui/PageFrame.vue';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import InvitationList from './InvitationList.vue';
import MemberList from './MemberList.vue';
import MissingPage from './MissingPage.vue';
import { useProfileStore } from './profile';

const profile = useProfileStore();
const dialog = useDialogStore();
const route = useRoute();
const slug = String(route.params.org);
const place = computed(() => profile.me?.organizations.find((o) => o.slug === slug));

const renaming = useAction(async (name: string) => {
  await profile.ask('PATCH', `/api/o/${slug}`, { name });
  await profile.loaded.reload();
}, { failed: 'The name was not changed.' });
async function rename(from: string) {
  const name = await dialog.prompt({ title: 'Rename the organization', message: 'Name', initial: from, confirmLabel: 'Rename' });
  if (name?.trim() && name !== from) await renaming.run(name);
}
</script>

<template>
  <PageFrame v-if="place" :title="place.name">
    <template v-if="place.role === 'owner'" #actions>
      <button type="button" class="btn quiet at-edge" :disabled="renaming.busy()" @click="rename(place.name)">Rename</button>
    </template>
    <div class="cards">
      <MemberList :org="slug" :organization="place.name" :owner="place.role === 'owner'" />
      <InvitationList v-if="place.role === 'owner'" :org="slug" />
    </div>
  </PageFrame>
  <MissingPage v-else about="This organization does not exist, or you have no access to it." />
</template>

<style scoped>
.cards {
  display: grid;
  gap: 16px;
}
</style>
