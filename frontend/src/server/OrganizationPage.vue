<script setup lang="ts">
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import { t } from '../i18n';
import AppMenu from '../ui/AppMenu.vue';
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

const TABS = [{ id: 'board', label: t('Board') }, { id: 'members', label: t('Members') }, { id: 'shipping', label: t('Shipping') }, { id: 'rules', label: t('Rules') }] as const;

const profile = useProfileStore();
const dialog = useDialogStore();
const route = useRoute();
const slug = String(route.params.org);
const place = computed(() => profile.me?.organizations.find((o) => o.slug === slug));

const renaming = useAction(async (name: string) => {
  await profile.ask('PATCH /api/o/{org}', { org: slug, body: { name } });
  await profile.loaded.reload();
}, { failed: t('The name was not changed.') });
async function rename(from: string) {
  const name = await dialog.prompt({ title: t('Rename organization'), message: t('Name'), initial: from, confirmLabel: t('Rename') });
  if (name?.trim() && name !== from) await renaming.run(name);
}
</script>

<template>
  <PageFrame v-if="place" class="organization" width="full">
    <template v-if="place.role === 'owner'" #actions>
      <span class="organization__more"><AppMenu :items="[{ id: 'rename', label: t('Rename'), icon: 'edit' }]" :label="t('More for {0}', place.name)" :disabled="renaming.busy()" @select="rename(place.name)" /></span>
    </template>
    <PageTabs v-slot="{ tab }" :label="place.name" :tabs="TABS" of-page>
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
/* After what the board has there. */
.organization__more {
  display: flex;
  order: 1;
}
/* The board has the whole window, everything else one column in its middle. */
.cards {
  display: grid;
  gap: 24px;
  width: min(720px, 100%);
  margin: 0 auto;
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
/* As on the computer of a person, only the board's own distance is around the columns. */
.organization :deep(.board) {
  margin: 0 calc(-1 * var(--page-side));
}
</style>
