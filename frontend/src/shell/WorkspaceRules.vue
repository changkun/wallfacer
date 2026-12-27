<script setup lang="ts">
// The rules of the organization that hold for the open workspace, and whether GitHub keeps
// people from doing otherwise as well. They are read here and changed at the server.
import { computed } from 'vue';
import { api } from '../api/client';
import type { BoardRules } from '../api/types';
import type { RuleHolder, RuleHolders, RuleName } from '../api/types.gen';
import { cost } from '../lib/format';
import { basename } from '../lib/paths';
import RuleList from '../rules/RuleList.vue';
import { LANDS } from '../shipping/choices';
import { inWorkspace } from '../stores/openWorkspace';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';

const props = defineProps<{ of: BoardRules }>();
const holders = useResource(async (signal) => (await api<RuleHolders>('GET', inWorkspace('/rules/holders'), undefined, signal)).holders ?? {}, { reloadOn: [() => props.of] });

const HOLDER: Record<RuleHolder, string> = {
  host: 'GitHub holds it, too.', wallfacer: 'Only Wallfacer holds it. On GitHub people can do otherwise.', unknown: 'Whether GitHub holds it, too, is not known.',
};
const notes = computed(() => {
  const all: Partial<Record<RuleName, string>> = {};
  for (const [rule, holder] of Object.entries(holders.data.value ?? {})) all[rule as RuleName] = HOLDER[holder];
  const here = Object.entries(props.of.lands ?? {}).map(([folder, way]) => `Work in ${basename(folder)} lands ${LANDS[way]}, in place of what is chosen under Shipping.`);
  if (props.of.rules.month_cost_usd) all.month_cost = `You have spent ${cost(props.of.spent)} this month.`;
  if (here.length) all.land = [...here, all.land ?? ''].join(' ').trim();
  return all;
});
</script>

<template>
  <div class="card">
    <RuleList :rules="of.rules" :notes="notes" />
    <LoadState v-if="holders.error.value" :of="holders" failed="Whether GitHub holds them, too, could not be loaded." />
  </div>
</template>
