<script setup lang="ts">
// What of the work is out and what is not. What waits for the person comes first, then how
// much is not released, with the button that releases it, and in the tabs the rest.
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import ErrorsTab from '../production/ErrorsTab.vue';
import { useProductionStore } from '../production/production';
import SourcesDialog from '../production/SourcesDialog.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import EmptyScene from '../ui/EmptyScene.vue';
import LoadState from '../ui/LoadState.vue';
import LogoMark from '../ui/LogoMark.vue';
import PageFrame from '../ui/PageFrame.vue';
import PageTabs from '../ui/PageTabs.vue';
import { useWhileSeen } from '../ui/whileSeen';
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
import ReleaseWall from './ReleaseWall.vue';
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
const open = useOpenWorkspaceStore();
const ui = useUiStore();

const repositories = computed(() => page.data.value?.repositories ?? []);
const several = computed(() => repositories.value.length > 1);
/** The one that the address names, or the first with something to do. */
const repository = computed(() => repositories.value.find((r) => r.name === route.query.repository)
  ?? repositories.value.find((r) => r.failure) ?? repositories.value.find((r) => r.by_tag && r.waiting_total) ?? repositories.value[0]);
const linkOf = (r: Repository) => ({ path: route.path, query: { ...route.query, repository: r.name } });
const needs = computed(() => !!page.data.value && needsOf(page.data.value, production.data.value).any);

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
const isWaiting = (r: Repository) => {
  const { own, others } = onItsWay(page.data.value!, r.folder);
  return r.waiting.length > 0 || own.length > 0 || others.length > 0 || !!r.problem;
};
const tabsOf = (r: Repository) => [
  ...(isWaiting(r) ? [{ id: 'unreleased', label: releases(r) ? 'Unreleased' : 'Commits' } as const] : []),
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
  <PageFrame class="shipping" title="Shipping" width="full">
    <template #before>
      <RepositoryTiles v-if="several" :repositories="repositories" :chosen="repository!.folder" :link-of="linkOf" />
    </template>
    <template v-if="(repository && offers.known) || page.loading.value" #name>
      <h1 v-if="!repository || !offers.known" class="shipping__blank" aria-label="Shipping" />
      <FirstChoice v-else-if="first" :offer="first" :text="found(first, repository.releases[0]?.tag, several)" :busy="offers.busy()" @take="offers.take(first)" @change="change(first.patch)" @aside="offers.putAside(first)" />
      <StandingHead v-else :repository="repository" />
    </template>
    <template v-if="repository && offers.known && !first" #actions>
      <a v-if="repository.url" class="icon-btn" :href="repository.url" target="_blank" rel="noopener" :aria-label="`${repository.name} on GitHub`" title="Open on GitHub"><LogoMark name="github" plain :size="18" /></a>
      <button v-if="offers.undecided && route.query.tab !== 'setup'" type="button" class="btn ghost" @click="show('setup')">Set up…</button>
      <ReleaseButton :repository="repository" :second="needs" @release="releasing = repository" />
    </template>
    <ReleaseWall v-if="repository && page.data.value" :page="page.data.value" :repository="repository" :releases-at="{ query: { ...route.query, tab: 'releases' } }" />
    <NeedsYou v-if="page.data.value" :page="page.data.value" :production="production.data.value" @changed="page.reload()" @errors-changed="production.reload()" />
    <LoadState :of="page" failed="The state of the repositories could not be loaded." :is-empty="nothing">
      <template #default="{ value }">
        <template v-if="repository">
          <PageTabs v-slot="{ tab }" label="Shipping" :tabs="tabsOf(repository)">
            <UnreleasedTab v-if="tab === 'unreleased'" :page="value" :repository="repository" @changed="page.reload()" />
            <ReleasesTab v-else-if="tab === 'releases'" :repository="repository" />
            <ActivityTab v-else-if="tab === 'activity'" :repository="repository" />
            <LoadState v-else-if="tab === 'errors'" :of="production" failed="The errors could not be loaded.">
              <template #default="{ value: state }"><ErrorsTab :state="state" @sources="choosingSources = true" @changed="production.reload()" /></template>
            </LoadState>
            <SetupTab v-else v-model:draft="draft" :repositories="value.repositories" :sources="sources" :above="first" @sources="choosingSources = true" />
          </PageTabs>
        </template>
      </template>
      <template #empty>
        <EmptyScene scene="shipping" line="No folder of this workspace is a git repository">
          <button type="button" class="btn" @click="ui.editWorkspaceId = open.id">Folders…</button>
        </EmptyScene>
      </template>
    </LoadState>
    <SourcesDialog v-if="choosingSources" @close="choosingSources = false" />
    <ReleaseDialog v-if="releasing" :repository="releasing" @close="releasing = null" @released="released" />
  </PageFrame>
</template>

<style scoped>
/* The wall goes from edge to edge, and all other parts are a column. */
.shipping {
  --column: 804px;
}
.shipping :deep(> :not(.wall)) {
  max-width: var(--column);
  margin-inline: auto;
}
/* The number and what is done about it are one line. */
.shipping :deep(> .page__head) {
  align-items: center;
  margin-bottom: 0;
}
/* Below the number, the button begins where the number does. */
@media (max-width: 600px) {
  .shipping :deep(.page__actions) {
    flex-direction: row-reverse;
  }
}
/* The room of the number until it is known. */
.shipping__blank {
  height: 72px;
  margin: 0;
}
</style>
