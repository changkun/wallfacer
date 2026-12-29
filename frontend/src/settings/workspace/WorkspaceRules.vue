<script setup lang="ts">
// The rules of the organization that hold for the open workspace, and whether GitHub keeps
// people from doing otherwise as well. They are read here and changed at the server.
import { computed } from 'vue';
import type { BoardRules } from '../../api/types';
import type { RuleHolder, RuleName } from '../../api/types.gen';
import { basename } from '../../lib/paths';
import RuleList from '../../rules/RuleList.vue';
import { LANDS } from '../../shipping/choices';
import { call } from '../../stores/call';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import SettingsCard from '../../ui/SettingsCard.vue';

const props = defineProps<{ of: BoardRules }>();
const holders = useResource(async (signal) => (await call('GET /rules/holders', { signal })).holders, { reloadOn: [() => props.of] });

const HOLDER: Record<RuleHolder, string> = {
  host: 'Enforced on GitHub', wallfacer: 'Not enforced on GitHub', unknown: 'Unknown on GitHub',
};
const held = computed(() => {
  const all: Partial<Record<RuleName, string>> = {};
  for (const [rule, holder] of Object.entries(holders.data.value ?? {})) all[rule as RuleName] = HOLDER[holder];
  return all;
});
const notes = computed<Partial<Record<RuleName, string>>>(() => {
  const here = Object.entries(props.of.lands).map(([folder, way]) => `In ${basename(folder)}, changes are merged ${LANDS[way]}, overriding the Shipping setting.`);
  return here.length ? { land: here.join(' ') } : {};
});
</script>

<template>
  <SettingsCard :title="`Rules of ${of.organization}`">
    <RuleList :rules="of.rules" :notes="notes" :holders="held" />
    <LoadState v-if="holders.error.value" :of="holders" failed="The GitHub settings could not be loaded." />
  </SettingsCard>
</template>
