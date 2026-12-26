<script setup lang="ts">
// Where the accepted work of the workspace is: what is on its way to the branch,
// whether the branch is healthy, and what users do not have yet. The branch and
// its releases belong to a repository, so with several each has its own part;
// what is on its way is one list for all.
import { computed, onMounted, ref } from 'vue';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import ComingRow from './ComingRow.vue';
import BranchFailure from './BranchFailure.vue';
import RepositoryPart from './RepositoryPart.vue';
import ReleaseDialog from './ReleaseDialog.vue';
import ShippingOffers from './ShippingOffers.vue';
import ShippingSection from './ShippingSection.vue';
import { PROBLEM, type Coming, type Page, type Repository } from './facts';
import { useShippingStore } from './state';
import { useWhileSeen } from '../ui/whileSeen';
import ProductionPart from '../production/ProductionPart.vue';
import SourcesDialog from '../production/SourcesDialog.vue';
import { useProductionStore } from '../production/production';

const EVERY_MS = 30_000;
const { page } = useShippingStore();
// Whoever read it before did so some time ago.
const production = useProductionStore().now;
const both = [page, production];
onMounted(() => both.forEach((part) => { if (!part.loading.value) void part.reload(); }));
useWhileSeen(() => both.forEach((part) => { void part.reload(); }), EVERY_MS);

const several = (all: Page) => all.repositories.length > 1;
const repositoryOf = (all: Page, work: Coming) => all.repositories.find((r) => r.name === work.repository)!;
/** The branches the work goes to, when they have one name. */
const target = (all: Page) => { const names = new Set(all.repositories.map((r) => r.branch)); return names.size === 1 ? [...names][0] : 'its branch'; };
const nothing = (all: Page) => !all.repositories.length;

/** What stands between this page and the host, each reason once. */
const problems = (all: Page) => [...new Set(all.repositories.flatMap((r) => r.problem ?? []))];

const releasing = ref<Repository | null>(null);
function released() { releasing.value = null; void page.reload(); }

const choosingSources = ref(false);
const connected = computed(() => !!production.data.value?.sources.length);
</script>

<template>
  <PageFrame title="Shipping">
    <ShippingOffers />
    <LoadState v-if="connected || production.error.value" :of="production" failed="It is not known what is wrong in production.">
      <template #default="{ value }"><ProductionPart v-if="value.sources.length" :state="value" @sources="choosingSources = true" /></template>
    </LoadState>
    <LoadState :of="page" failed="The state of the work could not be loaded." :is-empty="nothing">
      <template #default="{ value }">
        <template v-for="r in value.repositories" :key="r.folder">
          <BranchFailure v-if="r.failure" :branch="several(value) ? `${r.branch} of ${r.name}` : r.branch" :folder="r.folder" :failure="r.failure" @changed="page.reload()" />
        </template>
        <p v-for="problem in problems(value)" :key="problem" class="shipping__none">
          {{ PROBLEM[problem] }}
          <RouterLink v-if="problem === 'not_connected' || problem === 'connection_ended'" to="/settings?tab=github">Settings</RouterLink>
        </p>
        <ShippingSection v-if="value.coming.length" :title="`On the way to ${target(value)}`">
          <ComingRow
            v-for="work in value.coming" :key="`${work.repository} ${work.task?.id}`" :work="work" :repository="repositoryOf(value, work)"
            :several="several(value)" @changed="page.reload()"
          />
        </ShippingSection>
        <p v-else class="shipping__none">No work is on the way to {{ target(value) }}.</p>
        <ShippingSection v-if="value.others.length" title="By others" :about="value.others_total > value.others.length ? `the last ${value.others.length} of ${value.others_total}` : undefined">
          <ComingRow
            v-for="work in value.others" :key="`${work.repository} ${work.pull?.number}`" :work="work" :repository="repositoryOf(value, work)"
            :several="several(value)" @changed="page.reload()"
          />
        </ShippingSection>
        <RepositoryPart v-for="r in value.repositories" :key="r.folder" :repository="r" :alone="!several(value)" @release="releasing = r" @changed="page.reload()" />
      </template>
      <template #empty><p class="shipping__none">No folder of this workspace is a git repository, so there is nothing to ship.</p></template>
    </LoadState>
    <p v-if="production.data.value && !connected" class="shipping__none">
      Errors of the released app can become tasks. <button type="button" class="btn quiet" @click="choosingSources = true">Connect a source…</button>
    </p>
    <SourcesDialog v-if="choosingSources" @close="choosingSources = false" />
    <ReleaseDialog v-if="releasing" :repository="releasing" @close="releasing = null" @released="released" />
  </PageFrame>
</template>

<style scoped>
.shipping__none {
  margin: 0;
  padding: 8px 10px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.shipping__none a {
  color: var(--ink);
}
</style>
