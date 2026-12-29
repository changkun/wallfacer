<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import PageFrame from '../ui/PageFrame.vue';
import PageTabs from '../ui/PageTabs.vue';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import BoardsTab from './BoardsTab.vue';
import InvitationList from './InvitationList.vue';
import MemberList from './MemberList.vue';
import MissingPage from './MissingPage.vue';
import { useProfileStore } from './profile';
import ProposedShipping from './ProposedShipping.vue';
import RulesTab from './RulesTab.vue';

const TABS = [{ id: 'board', label: 'Board' }, { id: 'members', label: 'Members' }, { id: 'shipping', label: 'Shipping' }, { id: 'rules', label: 'Rules' }] as const;

const profile = useProfileStore();
const dialog = useDialogStore();
const route = useRoute();
const slug = String(route.params.org);
const place = computed(() => profile.me?.organizations.find((o) => o.slug === slug));

const renaming = useAction(async (name: string) => {
  await profile.ask('PATCH /api/o/{org}', { org: slug, body: { name } });
  await profile.loaded.reload();
}, { failed: 'The name was not changed.' });
async function rename(from: string) {
  const name = await dialog.prompt({ title: 'Rename the organization', message: 'Name', initial: from, confirmLabel: 'Rename' });
  if (name?.trim() && name !== from) await renaming.run(name);
}
</script>

<template>
  <PageFrame v-if="place" class="organization" :title="place.name" width="full">
    <template v-if="place.role === 'owner'" #actions>
      <button type="button" class="btn quiet at-edge" :disabled="renaming.busy()" @click="rename(place.name)">Rename</button>
    </template>
    <PageTabs v-slot="{ tab }" :label="place.name" :tabs="TABS">
      <BoardsTab v-if="tab === 'board'" :org="slug" :organization="place.name" />
      <div v-else-if="tab === 'shipping'" class="cards">
        <ProposedShipping :org="slug" :organization="place.name" :owner="place.role === 'owner'" />
      </div>
      <RulesTab v-else-if="tab === 'rules'" class="cards" :org="slug" :organization="place.name" :owner="place.role === 'owner'" />
      <div v-else class="cards">
        <MemberList :org="slug" :organization="place.name" :owner="place.role === 'owner'" />
        <InvitationList v-if="place.role === 'owner'" :org="slug" />
      </div>
    </PageTabs>
  </PageFrame>
  <MissingPage v-else about="This organization does not exist, or you have no access to it." />
</template>

<style scoped>
.cards {
  display: grid;
  gap: 16px;
  max-width: 800px;
}
/* The columns of the board scroll and the page does not, unless the window is too low
   for them. */
.organization:has(.team) {
  display: flex;
  flex-direction: column;
  flex: 1 1 0;
  min-height: 420px;
  padding-bottom: 0;
}
.organization:has(.team) > :deep([role="tabpanel"]) {
  flex: 1;
  min-height: 0;
  display: flex;
}
/* The columns begin where the text over them does. */
.organization :deep(.board) {
  margin: 0 calc(-1 * min(var(--sp-5), var(--page-side)));
}
</style>
