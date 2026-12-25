<script setup lang="ts">
// Where the accepted work of the workspace is: what is on its way to the branch,
// whether the branch is healthy, and what users do not have yet. The branch and
// its releases belong to a repository, so with several each has its own part;
// what is on its way is one list for all.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import { useTaskStore } from '../stores/tasks';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import ComingRow from './ComingRow.vue';
import BranchFailure from './BranchFailure.vue';
import RepositoryPart from './RepositoryPart.vue';
import ReleaseDialog from './ReleaseDialog.vue';
import ShippingSection from './ShippingSection.vue';
import { PROBLEM, type Page, type Repository } from './facts';
import { useWhileSeen } from './whileSeen';

const tasks = useTaskStore();
// A task that is accepted, lands or is taken back changes the page.
const states = computed(() => tasks.tasks.map((t) => `${t.id}:${t.status}`).join());
const page = useResource(() => api<Page>('GET', '/api/shipping'), { reloadOn: [states] });
useWhileSeen(page.reload);

const branchOf = (all: Page, name: string) => all.repositories.find((r) => r.name === name)?.branch ?? '';
/** The branches the work goes to, when they have one name. */
const target = (all: Page) => { const names = new Set(all.repositories.map((r) => r.branch)); return names.size === 1 ? [...names][0] : 'its branch'; };
const nothing = (all: Page) => !all.repositories.length;

/** What stands between this page and the host, each reason once. */
const problems = (all: Page) => [...new Set(all.repositories.flatMap((r) => r.problem ?? []))];

const releasing = ref<Repository | null>(null);
function released() { releasing.value = null; void page.reload(); }
</script>

<template>
  <PageFrame title="Shipping">
    <LoadState :of="page" failed="The state of the work could not be loaded." :is-empty="nothing">
      <template #default="{ value }">
        <template v-for="r in value.repositories" :key="r.folder">
          <BranchFailure v-if="r.failure" :branch="value.repositories.length > 1 ? `${r.branch} of ${r.name}` : r.branch" :failure="r.failure" />
        </template>
        <p v-for="problem in problems(value)" :key="problem" class="shipping__none">
          {{ PROBLEM[problem] }}
          <RouterLink v-if="problem === 'not_connected' || problem === 'connection_ended'" to="/settings?tab=github">Settings</RouterLink>
        </p>
        <ShippingSection v-if="value.coming.length" :title="`On the way to ${target(value)}`">
          <ComingRow
            v-for="work in value.coming" :key="`${work.repository} ${work.task?.id}`" :work="work" :branch="branchOf(value, work.repository)"
            :repository="value.repositories.length > 1 ? work.repository : undefined"
          />
        </ShippingSection>
        <p v-else class="shipping__none">No work is on the way to {{ target(value) }}.</p>
        <ShippingSection v-if="value.others.length" title="By others" :about="value.others_total > value.others.length ? `the last ${value.others.length} of ${value.others_total}` : undefined">
          <ComingRow
            v-for="work in value.others" :key="`${work.repository} ${work.pull?.number}`" :work="work" :branch="branchOf(value, work.repository)"
            :repository="value.repositories.length > 1 ? work.repository : undefined"
          />
        </ShippingSection>
        <RepositoryPart v-for="r in value.repositories" :key="r.folder" :repository="r" :alone="value.repositories.length === 1" @release="releasing = r" />
      </template>
      <template #empty><p class="shipping__none">No folder of this workspace is a git repository, so there is nothing to ship.</p></template>
    </LoadState>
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
