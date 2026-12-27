<script setup lang="ts">
// The teams in Linear whose issues a workspace offers for a task.
import { computed } from 'vue';
import { api } from '../api/client';
import type { Full, Workspace } from '../api/types';
import type { LinearTeamList } from '../api/types.gen';
import AppSwitch from '../ui/AppSwitch.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';

const props = defineProps<{ workspace: Workspace; busy: boolean }>();
const emit = defineEmits<{ save: [patch: { linear_teams: string[] }] }>();

const teams = useResource((signal) => api<Full<LinearTeamList>>('GET', '/api/linear/teams', undefined, signal));
const chosen = computed(() => props.workspace.linear_teams);
/** Those that were chosen and that the person is in no more, so that they can be taken away. */
const others = computed(() => chosen.value.filter((key) => !teams.data.value?.teams.some((t) => t.key === key)).map((key) => ({ key, name: 'Not one of your teams' })));

const choose = (key: string, on: boolean) => emit('save', { linear_teams: on ? [...chosen.value, key] : chosen.value.filter((k) => k !== key) });
</script>

<template>
  <LoadState :of="teams" failed="The teams could not be loaded." :is-empty="(value) => !value.teams.length && !others.length">
    <template #empty><p class="workspace-teams__none">You are in no team.</p></template>
    <template #default="{ value }">
      <div class="card">
        <div class="rows">
          <div v-for="team in [...value.teams, ...others]" :key="team.key" class="row">
            <span class="row-main">
              <span class="row-title">{{ team.name }}</span>
              <span class="row-help">{{ team.key }}</span>
            </span>
            <span class="row-end"><AppSwitch :on="chosen.includes(team.key)" :label="team.name" hide-label :busy="busy" @change="choose(team.key, $event)" /></span>
          </div>
        </div>
      </div>
      <p class="workspace-teams__none">{{ chosen.length ? 'A task can begin with an issue of these teams.' : 'While none is on, a task can begin with an issue of any of them.' }}</p>
    </template>
  </LoadState>
</template>

<style scoped>
.workspace-teams__none {
  margin: 8px 0 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
