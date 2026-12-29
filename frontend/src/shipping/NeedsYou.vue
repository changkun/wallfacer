<script setup lang="ts">
// What waits for the person: a branch or an app that is broken, errors of the released
// app that nobody repairs, and work that goes on after a press.
import { computed } from 'vue';
import AddressDown from '../production/AddressDown.vue';
import ErrorRow from '../production/ErrorRow.vue';
import { downOf, waitsForMe, type State } from '../production/production';
import BranchFailure from './BranchFailure.vue';
import ComingRow from './ComingRow.vue';
import DeploymentRow from './DeploymentRow.vue';
import type { Page } from './facts';
import { approvals, sorted } from './needs';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ page: Page; /** Nothing while no source is connected. */ production?: State }>();
defineEmits<{ changed: []; errorsChanged: [] }>();

const several = computed(() => props.page.repositories.length > 1);
const works = computed(() => sorted(props.page).needing);
const deployments = computed(() => approvals(props.page));
const down = computed(() => (props.production ? downOf(props.production) : []));
const errors = computed(() => (props.production?.errors ?? []).filter((note) => waitsForMe(note) && !down.value.some((d) => d.note === note)));
</script>

<template>
  <AddressDown v-for="d in down" :key="d.note.fault.id" :note="d.note" :source="d.source" @changed="$emit('errorsChanged')" />
  <template v-for="r in page.repositories" :key="r.folder">
    <BranchFailure v-if="r.failure" :branch="several ? `${r.branch} of ${r.name}` : r.branch" :folder="r.folder" :failure="r.failure" @changed="$emit('changed')" />
  </template>
  <ShippingSection v-if="errors.length || works.length || deployments.length" title="Needs you">
    <ErrorRow v-for="note in errors" :key="`${note.source} ${note.fault.id}`" :note="note" @changed="$emit('errorsChanged')" />
    <ComingRow v-for="{ work, repository } in works" :key="`${work.repository} ${work.pull?.number}`" :work="work" :repository="repository" :several="several" @changed="$emit('changed')" />
    <DeploymentRow v-for="d in deployments" :key="`${d.environment} ${d.commit}`" :deployment="d" />
  </ShippingSection>
</template>
