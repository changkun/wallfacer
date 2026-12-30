<script setup lang="ts">
// The rules of the organization that hold for the open workspace, and whether GitHub keeps
// people from doing otherwise as well. They are read here and changed at the server.
import { computed } from 'vue';
import type { BoardRules } from '../../api/types';
import type { RuleHolder, RuleName, ShippingLand } from '../../api/types.gen';
import { t } from '../../i18n';
import { sentences } from '../../lib/format';
import { basename } from '../../lib/paths';
import RuleList from '../../rules/RuleList.vue';
import { call } from '../../stores/call';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import SettingsCard from '../../ui/SettingsCard.vue';

const props = defineProps<{ of: BoardRules }>();
const holders = useResource(async (signal) => (await call('GET /rules/holders', { signal })).holders, { reloadOn: [() => props.of] });

const HOLDER: Record<RuleHolder, string> = {
  host: t('Enforced on GitHub'), wallfacer: t('Not enforced on GitHub'), unknown: t('Unknown on GitHub'),
};
/** What a rule changes in a folder. */
const LANDS_IN: Record<ShippingLand, (folder: string) => string> = {
  here: (folder) => t('In {0}, changes are merged on this computer, overriding the Shipping setting.', folder),
  push: (folder) => t('In {0}, changes are merged by push, overriding the Shipping setting.', folder),
  pull: (folder) => t('In {0}, changes are merged by pull request, overriding the Shipping setting.', folder),
  pull_auto: (folder) => t('In {0}, changes are merged by pull request with auto-merge, overriding the Shipping setting.', folder),
};
const held = computed(() => {
  const all: Partial<Record<RuleName, string>> = {};
  for (const [rule, holder] of Object.entries(holders.data.value ?? {})) all[rule as RuleName] = HOLDER[holder];
  return all;
});
const notes = computed<Partial<Record<RuleName, string>>>(() => {
  const here = Object.entries(props.of.lands).map(([folder, way]) => LANDS_IN[way](basename(folder)));
  return here.length ? { land: sentences(...here) } : {};
});
</script>

<template>
  <SettingsCard title="Rules">
    <RuleList :rules="of.rules" :notes="notes" :holders="held" />
    <LoadState v-if="holders.error.value" :of="holders" failed="The GitHub settings could not be loaded." />
  </SettingsCard>
</template>
