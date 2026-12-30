<script setup lang="ts">
// What is on its way to the branch of a repository and needs nobody.
import { computed } from 'vue';
import AddressDown from '../production/AddressDown.vue';
import type { State } from '../production/production';
import BranchFailure from './BranchFailure.vue';
import ComingRow from './ComingRow.vue';
import type { Page, Repository } from './facts';
import { onItsWay } from './needs';
import ShippingSection from './ShippingSection.vue';

const props = defineProps<{ page: Page; /** Nothing while no source is connected. */ production?: State; repository: Repository }>();
defineEmits<{ changed: []; errorsChanged: [] }>();

const goes = computed(() => onItsWay(props.page, props.production, props.repository.folder));
/** The host was asked for the newest of others only, and says how many there are in all repositories. */
const unseen = computed(() => props.page.others_total - props.page.others.length);
</script>

<template>
  <ShippingSection v-if="goes.any" :title="t('Pending', { as: 'of merges' })" :about="unseen > 0 ? t('{0} more on GitHub', unseen) : undefined">
    <AddressDown v-for="d in goes.down" :key="d.note.fault.id" :note="d.note" :source="d.source" @changed="$emit('errorsChanged')" />
    <BranchFailure v-for="failure in goes.failing" :key="failure.commit" :branch="repository.branch" :folder="repository.folder" :failure="failure" @changed="$emit('changed')" />
    <ComingRow v-for="{ work } in goes.works" :key="`${work.task?.id} ${work.pull?.number}`" :work="work" :repository="repository" :several="false" @changed="$emit('changed')" />
  </ShippingSection>
</template>
