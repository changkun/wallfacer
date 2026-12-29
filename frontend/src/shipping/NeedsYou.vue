<script setup lang="ts">
// What waits for the person, the worst first: an app or a branch that is broken, a release that
// was not made by itself, errors of the released app that nobody repairs, and pull requests and deployments that go on after a press.
import { computed } from 'vue';
import AddressDown from '../production/AddressDown.vue';
import ErrorRow from '../production/ErrorRow.vue';
import type { State } from '../production/production';
import BranchFailure from './BranchFailure.vue';
import BrokenRow from './BrokenRow.vue';
import ComingRow from './ComingRow.vue';
import DeploymentRow from './DeploymentRow.vue';
import type { Page } from './facts';
import { needsOf } from './needs';

const props = defineProps<{ page: Page; /** Nothing while no source is connected. */ production?: State }>();
defineEmits<{ changed: []; errorsChanged: [] }>();

const several = computed(() => props.page.repositories.length > 1);
const needs = computed(() => needsOf(props.page, props.production));
</script>

<template>
  <section v-if="needs.count" class="card needs" aria-label="Waiting">
    <ul>
      <AddressDown v-for="d in needs.down" :key="d.note.fault.id" :note="d.note" :source="d.source" @changed="$emit('errorsChanged')" />
      <BranchFailure
        v-for="{ repository: r, failure } in needs.failing" :key="r.folder"
        :branch="several ? `${r.branch} of ${r.name}` : r.branch" :folder="r.folder" :failure="failure" @changed="$emit('changed')"
      />
      <BrokenRow v-for="{ repository: r, failed } in needs.unreleased" :key="`${r.folder} release`" :title="`${failed.version}${several ? ` of ${r.name}` : ''} was not released`" :label="`Release of ${r.name}`">
        <p>{{ failed.reason }}</p>
      </BrokenRow>
      <ErrorRow v-for="note in needs.errors" :key="`${note.source} ${note.fault.id}`" :note="note" @changed="$emit('errorsChanged')" />
      <ComingRow v-for="{ work, repository } in needs.works" :key="`${work.repository} ${work.pull?.number}`" :work="work" :repository="repository" :several="several" @changed="$emit('changed')" />
      <DeploymentRow v-for="d in needs.deployments" :key="`${d.environment} ${d.commit}`" :deployment="d" />
    </ul>
  </section>
</template>

<style scoped>
/* Its frame stands outside of the edge that its text has with the rest of the page. */
.needs {
  --side: 16px;
  margin: 0 calc(-1 * var(--side)) 26px;
  box-shadow: var(--sh-2);
}
.needs ul {
  margin: 0;
  padding: 4px var(--side);
  list-style: none;
}
.needs ul > :deep(* + *) {
  box-shadow: 0 -1px var(--rule);
}
.needs :deep(.ship-row) {
  margin: 0 calc(-1 * var(--side));
  padding: 2px var(--side);
  border-radius: 0;
}
@media (max-width: 720px) {
  .needs {
    --side: 10px;
  }
}
/* What the person does first is the one button of the page. */
.needs ul > :deep(:first-child .btn.lead) {
  background: var(--ink);
  color: var(--bg);
}
</style>
