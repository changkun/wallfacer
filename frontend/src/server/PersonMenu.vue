<script setup lang="ts">
// The menu of the person: their organizations, their account and the way out.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import PersonMark from '../ui/PersonMark.vue';
import { useAction } from '../ui/action';
import { barIsTight } from '../ui/bar';
import { useNewOrganization } from './newOrganization';
import { useProfileStore } from './profile';

const profile = useProfileStore();
const route = useRoute();
const router = useRouter();

const places = computed(() => profile.me?.organizations ?? []);
/** The one on screen, or else the one that was open last. */
const here = computed(() => places.value.find((o) => o.slug === route.params.org) ?? places.value.find((o) => o.slug === profile.me?.open));

const SLUG = 'o:';
const items = computed<MenuItem[]>(() => [
  ...places.value.map((o) => ({ id: SLUG + o.slug, label: o.name, checked: o.slug === here.value?.slug })),
  { id: 'new', label: t('New organization…'), icon: 'add' },
  { id: 'account', label: t('Account'), hint: profile.me?.name, icon: 'user', separated: true },
  { id: 'leave', label: t('Sign out'), icon: 'sign-out' },
]);

const opening = useAction(async (organization: string) => {
  await profile.ask('PUT /api/me/organization', { body: { organization } });
  await router.push(`/o/${organization}`);
  await profile.loaded.reload();
}, { failed: t('The organization was not opened.') });
const newOrganization = useNewOrganization();
const leaving = useAction(() => profile.signOut(), { failed: t('You were not signed out.') });

function select(id: string) {
  if (id === 'new') void newOrganization();
  else if (id === 'account') void router.push('/account');
  else if (id === 'leave') void leaving.run();
  else void opening.run(id.slice(SLUG.length));
}
</script>

<template>
  <AppMenu
    v-if="profile.me" :items="items" label="Organizations and account" button-class="btn quiet person-menu"
    :disabled="opening.busy()" @select="select"
  >
    <span v-if="barIsTight" class="person-menu__alone" role="img" :aria-label="profile.me.name"><PersonMark :name="profile.me.name" :picture="profile.me.picture" /></span>
    <template v-else>
      <PersonMark :name="profile.me.name" :picture="profile.me.picture" />
      <span class="person-menu__name">{{ profile.me.name }}</span>
    </template>
    <AppIcon name="chevron-down" :size="12" />
  </AppMenu>
</template>

<style scoped>
.person-menu__name {
  max-width: 160px;
  overflow: hidden;
  text-overflow: ellipsis;
  /* The line is as high as its letters, which cuts the ends of some. */
  line-height: 1.4;
}
.person-menu__alone {
  display: flex;
}
</style>
