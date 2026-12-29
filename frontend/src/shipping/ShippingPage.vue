<script setup lang="ts">
// What of the work is out and what is not. What waits for the person comes first, then how
// much is ready to go out, with the button that releases it, and below that the work itself.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { workspaceSettings } from '../lib/links';
import ErrorsTab from '../production/ErrorsTab.vue';
import { useProductionStore } from '../production/production';
import SourcesDialog from '../production/SourcesDialog.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight, useBarCommands } from '../ui/bar';
import EmptyPage from '../ui/EmptyPage.vue';
import InBar from '../ui/InBar.vue';
import LoadState from '../ui/LoadState.vue';
import LogoMark from '../ui/LogoMark.vue';
import PageFrame from '../ui/PageFrame.vue';
import PageTabs from '../ui/PageTabs.vue';
import { useWhileSeen } from '../ui/whileSeen';
import { releases } from './answer';
import type { Patch } from './choices';
import type { Page, Repository } from './facts';
import { needsOf, onItsWay } from './needs';
import NeedsYou from './NeedsYou.vue';
import { useOffersStore } from './offers';
import ReleaseButton from './ReleaseButton.vue';
import ReleaseDialog from './ReleaseDialog.vue';
import ReleasesTab from './ReleasesTab.vue';
import RepositoryTiles from './RepositoryTiles.vue';
import ShipSetup from './ShipSetup.vue';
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
  ?? repositories.value.find((r) => r.failure) ?? repositories.value.find((r) => r.failed_release) ?? repositories.value.find((r) => r.by_tag && r.waiting_total) ?? repositories.value[0]);
const linkOf = (r: Repository) => ({ path: route.path, query: { ...route.query, repository: r.name } });
const needs = computed(() => !!page.data.value && needsOf(page.data.value, production.data.value).count > 0);

const github = computed(() => repository.value?.url || undefined);
const SETUP = workspaceSettings('shipping');
useBarCommands(() => (!repository.value ? [] : [
  { id: 'setup', label: 'Setup', icon: 'settings', run: () => { void router.push(SETUP); } },
  ...(github.value ? [{ id: 'github', label: 'GitHub', icon: 'github', run: () => { window.open(github.value, '_blank', 'noopener'); } } as const] : []),
]));

// Until a repository makes releases, the page has what was found in it, and the way to begin.
const open = useOpenWorkspaceStore();
const draft = ref<Patch | null>(null);
watch(() => repository.value?.folder, () => { draft.value = null; });
const isUnset = (r: Repository) => !r.by_tag && (open.state?.workspace.shipping_of[r.folder] ?? open.state?.workspace.shipping)?.release === 'none';
const offer = computed(() => offers.offers.find((o) => (!o.names.length || o.names.includes(repository.value?.name ?? ''))
  && (offers.undecided || (o.shipping.release === 'tag' && !!repository.value && isUnset(repository.value)))));
function begin({ folder }: Repository) {
  const { shipping, shipping_of, folders } = open.state!.workspace;
  const own = shipping_of[folder];
  draft.value = own || folders.length > 1 ? { shipping_of: { ...shipping_of, [folder]: own ?? shipping } } : { shipping };
}
const hasHead = (r: Repository) => releases(r) || offers.undecided;

const sources = computed(() => production.data.value?.sources.length ?? 0);
const choosingSources = ref(false);
type Tab = 'unreleased' | 'releases' | 'errors';
const show = (tab: Tab) => router.replace({ query: { ...route.query, tab } });
const isWaiting = (r: Repository) => r.waiting.length > 0 || !!r.problem || onItsWay(page.data.value!, production.data.value, r.folder).any;
const tabsOf = (r: Repository) => [
  ...(!releases(r) || isWaiting(r) ? [{ id: 'unreleased', label: releases(r) ? 'Unreleased' : 'Commits' } as const] : []),
  ...(r.releases.length || r.deployed.length ? [{ id: 'releases', label: 'Releases' } as const] : []),
  ...(sources.value || production.error.value ? [{ id: 'errors', label: 'Errors' } as const] : []),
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
    <template v-if="repository ? hasHead(repository) || !offers.known : page.loading.value" #name>
      <h1 v-if="!repository || !offers.known" class="shipping__blank" aria-label="Shipping" />
      <StandingHead v-else :repository="repository" />
    </template>
    <template v-if="repository && offers.known && hasHead(repository)" #actions>
      <button v-if="isUnset(repository) && !offer && !draft" type="button" class="btn ghost" @click="begin(repository)">Set up…</button>
      <ReleaseButton v-else :repository="repository" :second="needs" @release="releasing = repository" />
    </template>
    <InBar v-if="repository && !barIsTight" place="tools">
      <RouterLink class="icon-btn" :to="SETUP" aria-label="Setup" title="Setup"><AppIcon name="settings" :size="16" /></RouterLink>
      <a v-if="github" class="icon-btn" :href="github" target="_blank" rel="noopener" :aria-label="`${repository!.name} on GitHub`" title="GitHub"><LogoMark name="github" plain :size="18" /></a>
    </InBar>
    <LoadState :of="page" failed="The repositories could not be loaded." :is-empty="nothing">
      <template #default="{ value }">
        <template v-if="repository">
          <PageTabs v-slot="{ tab }" label="Shipping" :tabs="tabsOf(repository)" of-page>
            <ShipSetup v-if="tab !== 'errors'" v-model:draft="draft" :repository="repository" :offer="offer" :first="!needs && !repository.by_tag" />
            <UnreleasedTab v-if="tab === 'unreleased'" :page="value" :production="production.data.value" :repository="repository" @changed="page.reload()" @errors-changed="production.reload()" />
            <ReleasesTab v-else-if="tab === 'releases'" :repository="repository" />
            <LoadState v-else :of="production" failed="The errors could not be loaded.">
              <template #default="{ value: state }"><ErrorsTab :state="state" @sources="choosingSources = true" @changed="production.reload()" /></template>
            </LoadState>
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
