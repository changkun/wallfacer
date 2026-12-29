<script setup lang="ts">
// What stands above the changes of a repository: why nothing more is known of the host, and
// what is on its way to the branch and needs nobody.
import { computed } from 'vue';
import AddressDown from '../production/AddressDown.vue';
import type { State } from '../production/production';
import LogoMark from '../ui/LogoMark.vue';
import BranchFailure from './BranchFailure.vue';
import ComingRow from './ComingRow.vue';
import { PROBLEM, type Page, type Repository } from './facts';
import { onItsWay } from './needs';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ page: Page; /** Nothing while no source is connected. */ production?: State; repository: Repository }>();
defineEmits<{ changed: []; errorsChanged: [] }>();

const goes = computed(() => onItsWay(props.page, props.production, props.repository.folder));
/** The host was asked for the newest of others only, and says how many there are in all repositories. */
const unseen = computed(() => props.page.others_total - props.page.others.length);
const problem = computed(() => props.repository.problem);
</script>

<template>
  <p v-if="problem" class="above__host">
    <LogoMark v-if="problem !== 'not_read'" name="github" plain :size="15" />
    <span>{{ PROBLEM[problem] }}</span>
    <RouterLink v-if="problem === 'not_connected' || problem === 'connection_ended'" class="btn quiet" to="/settings?tab=github">Connect…</RouterLink>
  </p>
  <ShippingSection v-if="goes.any" title="Pending" :about="unseen > 0 ? `${unseen} more on GitHub` : undefined">
    <AddressDown v-for="d in goes.down" :key="d.note.fault.id" :note="d.note" :source="d.source" @changed="$emit('errorsChanged')" />
    <BranchFailure v-for="failure in goes.failing" :key="failure.commit" :branch="repository.branch" :folder="repository.folder" :failure="failure" @changed="$emit('changed')" />
    <ComingRow v-for="{ work } in goes.works" :key="`${work.task?.id} ${work.pull?.number}`" :work="work" :repository="repository" :several="false" @changed="$emit('changed')" />
  </ShippingSection>
</template>

<style scoped>
.above__host {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 10px;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
</style>
