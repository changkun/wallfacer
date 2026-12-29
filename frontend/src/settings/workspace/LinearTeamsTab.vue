<script setup lang="ts">
// The teams in Linear whose issues a workspace offers for a task.
import { computed } from 'vue';
import type { Workspace } from '../../api/types';
import { plural } from '../../lib/format';
import { call } from '../../stores/call';
import AppSwitch from '../../ui/AppSwitch.vue';
import LoadState from '../../ui/LoadState.vue';
import { useResource } from '../../ui/resource';
import SettingsCard from '../../ui/SettingsCard.vue';
import { useSaving } from './saving';

const props = defineProps<{ workspace: Workspace }>();
const { save, busy } = useSaving(() => props.workspace);

const teams = useResource((signal) => call('GET /api/linear/teams', { signal }));
const chosen = computed(() => props.workspace.linear_teams);
/** Those that were chosen and that the person is in no more, so that they can be taken away. */
const others = computed(() => chosen.value.filter((key) => !teams.data.value?.teams.some((t) => t.key === key)).map((key) => ({ key, name: 'You are not in this team' })));

const choose = (key: string, on: boolean) => save({ linear_teams: on ? [...chosen.value, key] : chosen.value.filter((k) => k !== key) });
</script>

<template>
  <LoadState :of="teams" failed="The teams could not be loaded." :is-empty="(value) => !value.teams.length && !others.length">
    <template #empty><p class="linear-teams__none">You are not in a Linear team.</p></template>
    <template #default="{ value }">
      <SettingsCard title="Linear teams" bare>
        <div class="row">
          <span class="row-main"><span class="row-title">Issues from</span></span>
          <span class="row-end linear-teams__which">{{ chosen.length ? plural(chosen.length, 'team') : 'All teams' }}</span>
        </div>
        <div v-for="team in [...value.teams, ...others]" :key="team.key" class="row">
          <span class="row-main"><span class="row-title">{{ team.name }}</span></span>
          <span class="row-end"><span class="linear-teams__key">{{ team.key }}</span><AppSwitch :on="chosen.includes(team.key)" :label="team.name" hide-label :busy="busy('linear_teams')" @change="choose(team.key, $event)" /></span>
        </div>
      </SettingsCard>
    </template>
  </LoadState>
</template>

<style scoped>
.linear-teams__which {
  font-size: var(--fs-base);
  color: var(--ink-2);
}
.linear-teams__key {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.linear-teams__none {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
