<script setup lang="ts">
// What of the work is out and what is not. What waits for the person comes first, then how
// much is ready to go out, with the button that releases it, and below that the work itself.
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { workspaceSettings } from '../lib/links';
import ErrorsTab from '../production/ErrorsTab.vue';
import { useProductionStore } from '../production/production';
import SourcesDialog from '../production/SourcesDialog.vue';
import { barIsTight, useBarCommands } from '../ui/bar';
import EmptyPage from '../ui/EmptyPage.vue';
import InBar from '../ui/InBar.vue';
import LoadState from '../ui/LoadState.vue';
import LogoMark from '../ui/LogoMark.vue';
import PageFrame from '../ui/PageFrame.vue';
import PageTabs from '../ui/PageTabs.vue';
import { useWhileSeen } from '../ui/whileSeen';
import AboveCommits from './AboveCommits.vue';
import ActivityTab from './ActivityTab.vue';
import { releases } from './answer';
import { found, type Patch } from './choices';
import type { Page, Repository } from './facts';
import FirstChoice from './FirstChoice.vue';
import { needsOf, onItsWay } from './needs';
import NeedsYou from './NeedsYou.vue';
import { useOffersStore } from './offers';
import ReleaseButton from './ReleaseButton.vue';
import ReleaseDialog from './ReleaseDialog.vue';
import ReleasesTab from './ReleasesTab.vue';
import RepositoryTiles from './RepositoryTiles.vue';
import SetupTab from './SetupTab.vue';
import StandingHead from './StandingHead.vue';
import { useShippingStore } from './state';
import UnreleasedTab from './UnreleasedTab.vue';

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
  ?? repositories.value.find((r) => r.failure) ?? repositories.value.find((r) => r.by_tag && r.waiting_total) ?? repositories.value[0]);
const linkOf = (r: Repository) => ({ path: route.path, query: { ...route.query, repository: r.name } });
const needs = computed(() => !!page.data.value && needsOf(page.data.value, production.data.value).count > 0);

const github = computed(() => repository.value?.url || undefined);
useBarCommands(() => (github.value ? [{ id: 'github', label: 'GitHub', icon: 'github', run: () => { window.open(github.value, '_blank', 'noopener'); } }] : []));

// The first time, what was found in the repositories stands where the number will be.
const first = computed(() => (offers.undecided && !draft.value ? offers.offers.find((o) => !o.names.length || o.names.includes(repository.value?.name ?? '')) : undefined));
const draft = ref<Patch | null>(null);
function change(patch: Patch) {
  draft.value = patch;
  void show('setup');
}

const sources = computed(() => production.data.value?.sources.length ?? 0);
const choosingSources = ref(false);
type Tab = 'unreleased' | 'releases' | 'activity' | 'errors' | 'setup';
const show = (tab: Tab) => router.replace({ query: { ...route.query, tab } });
const isComing = (r: Repository) => onItsWay(page.data.value!, production.data.value, r.folder).any;
const isWaiting = (r: Repository) => r.waiting.length > 0 || isComing(r) || !!r.problem;
const tabsOf = (r: Repository) => [
  ...(releases(r) && isWaiting(r) ? [{ id: 'unreleased', label: 'Unreleased' } as const] : []),
  ...(r.releases.length || r.deployed.length ? [{ id: 'releases', label: 'Releases' } as const] : []),
  { id: 'activity', label: 'Activity' } as const,
  ...(sources.value || production.error.value ? [{ id: 'errors', label: 'Errors' } as const] : []),
  { id: 'setup', label: 'Setup' } as const,
];

const releasing = ref<Repository | null>(null);
function released() {
  releasing.value = null;
  void show('releases');
  void page.reload();
}
const nothing = (all: Page) => !all.repositories.length;
</script>

<template>
  <PageFrame class="shipping" title="Shipping">
    <template #before>
      <NeedsYou v-if="page.data.value" :page="page.data.value" :production="production.data.value" @changed="page.reload()" @errors-changed="production.reload()" />
      <RepositoryTiles v-if="several" :repositories="repositories" :chosen="repository!.folder" :link-of="linkOf" />
    </template>
    <template v-if="repository ? first || releases(repository) : page.loading.value" #name>
      <h1 v-if="!repository || !offers.known" class="shipping__blank" aria-label="Shipping" />
      <FirstChoice v-else-if="first" :offer="first" :text="found(first, repository.releases[0]?.tag, several)" :busy="offers.busy()" @take="offers.take(first)" @change="change(first.patch)" @aside="offers.putAside(first)" />
      <StandingHead v-else :repository="repository" />
    </template>
    <template v-if="repository && offers.known && !first && releases(repository)" #actions>
      <ReleaseButton :repository="repository" :second="needs" @release="releasing = repository" />
    </template>
    <InBar v-if="github && !barIsTight" place="tools">
      <a class="icon-btn" :href="github" target="_blank" rel="noopener" :aria-label="`${repository!.name} on GitHub`" title="GitHub"><LogoMark name="github" plain :size="18" /></a>
    </InBar>
    <LoadState :of="page" failed="The repositories could not be loaded." :is-empty="nothing">
      <template #default="{ value }">
        <template v-if="repository">
          <PageTabs v-slot="{ tab }" label="Shipping" :tabs="tabsOf(repository)" of-page>
            <UnreleasedTab v-if="tab === 'unreleased'" :page="value" :production="production.data.value" :repository="repository" @changed="page.reload()" @errors-changed="production.reload()" />
            <ReleasesTab v-else-if="tab === 'releases'" :repository="repository" />
            <template v-else-if="tab === 'activity'">
              <AboveCommits v-if="!releases(repository)" :page="value" :production="production.data.value" :repository="repository" @changed="page.reload()" @errors-changed="production.reload()" />
              <ActivityTab :repository="repository" :heading="!releases(repository) && isComing(repository) ? 'Commits' : ''" />
            </template>
            <LoadState v-else-if="tab === 'errors'" :of="production" failed="The errors could not be loaded.">
              <template #default="{ value: state }"><ErrorsTab :state="state" @sources="choosingSources = true" @changed="production.reload()" /></template>
            </LoadState>
            <SetupTab v-else v-model:draft="draft" :repositories="value.repositories" :sources="sources" :above="first" @sources="choosingSources = true" />
          </PageTabs>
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
/* What is ready and the button that releases it are one line, on a phone too. */
.shipping :deep(> .page__head) {
  flex-wrap: nowrap;
  align-items: center;
}
.shipping :deep(.page__name) {
  flex-basis: 0;
}
/* The room of the heading until it is known. */
.shipping__blank {
  height: 50px;
  margin: 0;
}
</style>
