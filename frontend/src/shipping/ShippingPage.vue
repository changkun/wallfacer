<script setup lang="ts">
// How the work of the workspace gets to its users. The heading says what they do not have
// yet; below it is what needs the person, then what the next release has, and in one line
// each what goes its way without them.
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useNow } from '../lib/useNow';
import ProductionFold from '../production/ProductionFold.vue';
import { useProductionStore } from '../production/production';
import SourcesDialog from '../production/SourcesDialog.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useWhileSeen } from '../ui/whileSeen';
import { answerOfAll } from './answer';
import { sentence } from './choices';
import { PROBLEM, type Page, type Repository } from './facts';
import NeedsPart from './NeedsPart.vue';
import OnTheWay from './OnTheWay.vue';
import RecordTab from './RecordTab.vue';
import ReleaseButton from './ReleaseButton.vue';
import ReleaseDialog from './ReleaseDialog.vue';
import ReleasedFold from './ReleasedFold.vue';
import RepositoryPart from './RepositoryPart.vue';
import ShippingFold from './ShippingFold.vue';
import ShippingOffers from './ShippingOffers.vue';
import { useShippingStore } from './state';
import WaitingRows from './WaitingRows.vue';
import WorkspaceShipping from './WorkspaceShipping.vue';

const EVERY_MS = 30_000;
const now = useNow();
const { page } = useShippingStore();
// Whoever read it before did so some time ago.
const production = useProductionStore().now;
const both = [page, production];
onMounted(() => both.forEach((part) => { if (!part.loading.value) void part.reload(); }));
useWhileSeen(() => both.forEach((part) => { void part.reload(); }), EVERY_MS);

const repositories = computed(() => page.data.value?.repositories ?? []);
const only = computed(() => (repositories.value.length === 1 ? repositories.value[0] : undefined));
// Until it is known, the line below the heading has its room.
const answer = computed(() => (repositories.value.length ? answerOfAll(page.data.value!, now.value) : { title: 'Shipping', about: page.data.value ? '' : '\u00a0' }));
const nothing = (all: Page) => !all.repositories.length;
/** What stands between this page and the host, each reason once. */
const problems = computed(() => [...new Set(repositories.value.flatMap((r) => r.problem ?? []))]);

const releasing = ref<Repository | null>(null);
const showReleased = ref(false);
function released() {
  releasing.value = null;
  showReleased.value = true;
  void page.reload();
}

const choosingSources = ref(false);
const connected = computed(() => !!production.data.value?.sources.length);

// The address says that the record is open, so that a link can lead to it.
const route = useRoute();
const router = useRouter();
const showRecord = computed({
  get: () => route.query.tab === 'record',
  set: (on) => { void router.replace({ query: { ...route.query, tab: on ? 'record' : undefined } }); },
});

const open = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const workspace = computed(() => open.state?.workspace);
const saving = useAction((patch: Parameters<typeof workspaces.update>[1]) => workspaces.update(open.id, patch), { failed: 'The change was not saved.' });
</script>

<template>
  <PageFrame :title="answer.title" :description="answer.about">
    <template v-if="only" #actions>
      <a v-if="only.url" class="btn quiet" :href="only.url" target="_blank" rel="noopener">Open on GitHub</a>
      <ReleaseButton :repository="only" @release="releasing = only" />
    </template>
    <p v-for="problem in problems" :key="problem" class="shipping__line">
      {{ PROBLEM[problem] }}
      <RouterLink v-if="problem === 'not_connected' || problem === 'connection_ended'" to="/settings?tab=github">Settings</RouterLink>
    </p>
    <ShippingOffers v-if="repositories.length" asks />
    <LoadState :of="page" failed="The state of the work could not be loaded." :is-empty="nothing">
      <template #default="{ value }">
        <NeedsPart :page="value" :production="production.data.value" @changed="page.reload()" @errors-changed="production.reload()" />
        <WaitingRows v-if="only" :repository="only" />
        <template v-else><RepositoryPart v-for="r in value.repositories" :key="r.folder" :repository="r" @release="releasing = r" /></template>
        <div class="shipping__folds">
          <OnTheWay :page="value" @changed="page.reload()" />
          <ReleasedFold v-model="showReleased" :repositories="value.repositories" />
          <LoadState v-if="connected || production.error.value" :of="production" failed="It is not known what is wrong in production.">
            <template #default="{ value: state }"><ProductionFold v-if="connected" :state="state" @sources="choosingSources = true" @changed="production.reload()" /></template>
          </LoadState>
          <ShippingFold v-model="showRecord" title="Record" about="Who accepted what"><RecordTab /></ShippingFold>
          <ShippingFold v-if="workspace" title="How it ships" :about="sentence(workspace.shipping)"><WorkspaceShipping :workspace="workspace" :open="false" @save="saving.run" /></ShippingFold>
        </div>
      </template>
      <template #empty><p class="shipping__line">No folder of this workspace is a git repository.</p></template>
    </LoadState>
    <p v-if="production.data.value && !connected" class="shipping__line">
      <button type="button" class="btn quiet at-edge" @click="choosingSources = true">Show errors of the released app…</button>
    </p>
    <SourcesDialog v-if="choosingSources" @close="choosingSources = false" />
    <ReleaseDialog v-if="releasing" :repository="releasing" @close="releasing = null" @released="released" />
  </PageFrame>
</template>

<style scoped>
.shipping__line {
  margin: 0 0 12px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.shipping__line a {
  color: var(--ink);
}
.shipping__folds {
  margin: 30px 0 12px;
  border-bottom: 1px solid var(--rule);
}
</style>
