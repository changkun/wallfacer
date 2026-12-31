<script setup lang="ts">
// What of the work is out and what is not, as groups of rows on one page: what waits for the
// person, what would go out with the next release, what is on its way there, what is out, and the
// errors of what is out. All but the first are about one repository.
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { t } from '../i18n';
import { workspaceSettings } from '../lib/links';
import ErrorList from '../production/ErrorList.vue';
import { useProductionStore } from '../production/production';
import SourcesDialog from '../production/SourcesDialog.vue';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight, useBarCommands } from '../ui/bar';
import EmptyPage from '../ui/EmptyPage.vue';
import InBar from '../ui/InBar.vue';
import LoadState from '../ui/LoadState.vue';
import LogoMark from '../ui/LogoMark.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useWhileSeen } from '../ui/whileSeen';
import DeploymentRow from './DeploymentRow.vue';
import type { Page, Repository } from './facts';
import HostProblem from './HostProblem.vue';
import { needsOf } from './needs';
import NeedsYou from './NeedsYou.vue';
import { useOffersStore } from './offers';
import PendingWork from './PendingWork.vue';
import ReleaseDialog from './ReleaseDialog.vue';
import ReleaseList from './ReleaseList.vue';
import RepositoryNames from './RepositoryNames.vue';
import ShippingSection from './ShippingSection.vue';
import { useShippingStore } from './state';
import UnreleasedChanges from './UnreleasedChanges.vue';

const EVERY_MS = 30_000;
const { page } = useShippingStore();
// Whoever read it before did so some time ago.
const production = useProductionStore().now;
const offers = useOffersStore();
const both = [page, production];
onMounted(() => {
  both.forEach((part) => { if (!part.loading.value) void part.reload(); });
  if (offers.known) void offers.reload();
});
useWhileSeen(() => both.forEach((part) => { void part.reload(); }), EVERY_MS);

const route = useRoute();
const router = useRouter();

const repositories = computed(() => page.data.value?.repositories ?? []);
const several = computed(() => repositories.value.length > 1);
/** The one that the address names, or the first with something to do. */
const repository = computed(() => repositories.value.find((r) => r.name === route.query.repository)
  ?? repositories.value.find((r) => r.failure) ?? repositories.value.find((r) => r.failed_release) ?? repositories.value.find((r) => r.by_tag && r.waiting_total) ?? repositories.value[0]);
const linkOf = (r: Repository) => ({ path: route.path, query: { repository: r.name } });
const waits = computed(() => !!page.data.value && needsOf(page.data.value, production.data.value).count > 0);
/** One that waits for the person is among what does. */
const deployed = computed(() => repository.value?.deployed.filter((d) => !d.waits) ?? []);

const github = computed(() => repository.value?.url || undefined);
const SETUP = workspaceSettings('shipping');
useBarCommands(() => (!repository.value ? [] : [
  { id: 'setup', label: t('Setup'), icon: 'settings', run: () => { void router.push(SETUP); } },
  ...(github.value ? [{ id: 'github', label: 'GitHub', icon: 'github', run: () => { window.open(github.value, '_blank', 'noopener'); } } as const] : []),
]));

const hasErrors = computed(() => !!production.data.value?.sources.length || !!production.error.value);
const choosingSources = ref(false);

// A link can lead to one of the groups, which is there once it is loaded.
const GROUPS = ['releases', 'errors'];
const wanted = ref('');
async function lead() {
  await nextTick();
  const group = GROUPS.includes(wanted.value) && document.getElementById(`shipping-${wanted.value}`);
  if (!group) return;
  wanted.value = '';
  group.scrollIntoView();
}
onMounted(() => {
  watch(() => route.query.tab, (tab) => { wanted.value = String(tab ?? ''); }, { immediate: true });
  watch([wanted, page.data, production.data, () => offers.known], lead, { immediate: true });
});

const releasing = ref<Repository | null>(null);
async function released() {
  releasing.value = null;
  await page.reload();
  wanted.value = 'releases';
}
const nothing = (all: Page) => !all.repositories.length;
</script>

<template>
  <PageFrame class="shipping even-steps" title="Shipping">
    <InBar v-if="repository && !barIsTight" place="tools">
      <RouterLink class="icon-btn" :to="SETUP" aria-label="Setup" title="Setup"><AppIcon name="settings" :size="16" /></RouterLink>
      <a v-if="github" class="icon-btn" :href="github" target="_blank" rel="noopener" :aria-label="t('{0} on GitHub', repository!.name)" title="GitHub"><LogoMark name="github" plain :size="18" /></a>
    </InBar>
    <LoadState :of="page" failed="The repositories could not be loaded." :is-empty="nothing" :lines="8">
      <template #default="{ value }">
        <NeedsYou :page="value" :production="production.data.value" @changed="page.reload()" @errors-changed="production.reload()" />
        <RepositoryNames v-if="several" :repositories="repositories" :chosen="repository!.folder" :link-of="linkOf" />
        <template v-if="repository && offers.known">
          <HostProblem v-if="repository.problem" :problem="repository.problem" />
          <UnreleasedChanges :repository="repository" :first="!waits" @release="releasing = repository" />
          <PendingWork :page="value" :production="production.data.value" :repository="repository" @changed="page.reload()" @errors-changed="production.reload()" />
          <ShippingSection v-if="deployed.length" title="Deployments">
            <DeploymentRow v-for="d in deployed" :key="d.environment" :folder="repository.folder" :deployment="d" />
          </ShippingSection>
          <ReleaseList id="shipping-releases" :repository="repository" />
          <LoadState v-if="hasErrors" :of="production" failed="The errors could not be loaded.">
            <template #default="{ value: state }"><ErrorList id="shipping-errors" :state="state" @sources="choosingSources = true" @changed="production.reload()" /></template>
          </LoadState>
        </template>
      </template>
      <template #empty>
        <EmptyPage line="No folder of this workspace is a git repository">
          <RouterLink class="btn" :to="workspaceSettings()">Folders…</RouterLink>
        </EmptyPage>
      </template>
    </LoadState>
    <SourcesDialog v-if="choosingSources" @close="choosingSources = false" />
    <ReleaseDialog v-if="releasing" :repository="releasing" @close="releasing = null" @released="released" />
  </PageFrame>
</template>

<style scoped>
/* The groups are told apart by room alone. */
.shipping :deep(> * + *) {
  margin-top: 26px;
}
</style>
