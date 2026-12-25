<script setup lang="ts">
// Chooses the fleet of agents that works on a task.
import { computed } from 'vue';
import { api } from '../api/client';
import type { Flow } from '../api/types';
import { coordinationOf } from '../agents/flowDraft';
import AppSelect from '../ui/AppSelect.vue';
import { useResource } from '../ui/resource';

/** Its slug. */
const fleet = defineModel<string>({ required: true });

const flows = useResource((signal) => api<Flow[] | null>('GET', '/api/flows', undefined, signal));
const HOW = {
  sequence: 'Its agents work one after the other.',
  lead: 'Its lead agent hands the work out. This is experimental.',
  mesh: 'Its agents hand work to each other. This is experimental.',
};
const fleets = computed(() => {
  const all = (flows.data.value ?? []).map((f) => ({ value: f.slug, label: f.name || f.slug, hint: HOW[coordinationOf(f)] }));
  return all.some((f) => f.value === fleet.value) ? all : [{ value: fleet.value, label: fleet.value }, ...all];
});
</script>

<template>
  <AppSelect v-model="fleet" :options="fleets" aria-label="The fleet of agents that works on it" block />
  <p v-if="flows.error.value" class="fleet-field__error" role="alert">
    The fleets could not be loaded. {{ flows.error.value }}
    <button type="button" class="btn quiet" :disabled="flows.loading.value" @click="flows.reload()">Try again</button>
  </p>
</template>

<style scoped>
.fleet-field__error {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
